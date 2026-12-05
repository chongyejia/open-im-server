package push

import (
	"context"
	"errors"
	"net"
	"testing"

	conf "github.com/openimsdk/open-im-server/v3/pkg/common/config"
	"github.com/openimsdk/protocol/msggateway"
	"github.com/openimsdk/protocol/sdkws"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"
)

type stubMsgGatewayServer struct {
	msggateway.UnimplementedMsgGatewayServer
	onlineUsers map[string]bool
	pushErr     error
}

func (s *stubMsgGatewayServer) SuperGroupOnlineBatchPushOneMsg(
	_ context.Context,
	req *msggateway.OnlineBatchPushOneMsgReq,
) (*msggateway.OnlineBatchPushOneMsgResp, error) {
	if s.pushErr != nil {
		return nil, s.pushErr
	}
	results := make([]*msggateway.SingleMsgToUserResults, 0, len(req.PushToUserIDs))
	for _, uid := range req.PushToUserIDs {
		results = append(results, &msggateway.SingleMsgToUserResults{
			UserID:     uid,
			OnlinePush: s.onlineUsers[uid],
		})
	}
	return &msggateway.OnlineBatchPushOneMsgResp{SinglePushResult: results}, nil
}

type stubDiscoveryConn struct {
	conns          []grpc.ClientConnInterface
	getConnsCalled int
	getConnCalled  int
}

func (s *stubDiscoveryConn) GetConns(_ context.Context, _ string, _ ...grpc.DialOption) ([]grpc.ClientConnInterface, error) {
	s.getConnsCalled++
	return s.conns, nil
}

func (s *stubDiscoveryConn) GetConn(_ context.Context, _ string, _ ...grpc.DialOption) (grpc.ClientConnInterface, error) {
	s.getConnCalled++
	return nil, nil
}

func (s *stubDiscoveryConn) GetSelfConnTarget() string { return "" }
func (s *stubDiscoveryConn) AddOption(_ ...grpc.DialOption) {}
func (s *stubDiscoveryConn) CloseConn(_ grpc.ClientConnInterface) {}
func (s *stubDiscoveryConn) IsSelfNode(_ grpc.ClientConnInterface) bool { return false }

func dialStubGatewayServer(t *testing.T, srvImpl *stubMsgGatewayServer) grpc.ClientConnInterface {
	t.Helper()
	lis := bufconn.Listen(1024 * 1024)
	srv := grpc.NewServer()
	msggateway.RegisterMsgGatewayServer(srv, srvImpl)
	go func() {
		_ = srv.Serve(lis)
	}()
	t.Cleanup(srv.Stop)

	conn, err := grpc.DialContext(
		context.Background(),
		"bufnet",
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return lis.Dial()
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func dialStubGateway(t *testing.T, onlineUsers map[string]bool) grpc.ClientConnInterface {
	return dialStubGatewayServer(t, &stubMsgGatewayServer{onlineUsers: onlineUsers})
}

func TestDefaultAllNodeUsesGetConnsFanoutInKubernetes(t *testing.T) {
	t.Setenv("RUNTIME_ENVIRONMENT", conf.KUBERNETES)

	connA := dialStubGateway(t, map[string]bool{"u1": true})
	connB := dialStubGateway(t, map[string]bool{"u2": true})
	disc := &stubDiscoveryConn{conns: []grpc.ClientConnInterface{connA, connB}}

	cfg := &Config{}
	cfg.Discovery.RpcService.MessageGateway = "msgGateway"
	cfg.RpcConfig.MaxConcurrentWorkers = 2

	pusher := NewDefaultAllNode(disc, cfg)
	pushTo := []string{"u1", "u2", "u3"}
	wsResults, err := pusher.GetConnsAndOnlinePush(context.Background(), &sdkws.MsgData{SendID: "sender"}, pushTo)
	require.NoError(t, err)
	require.Equal(t, 1, disc.getConnsCalled)
	require.Equal(t, 0, disc.getConnCalled)

	failed := pusher.GetOnlinePushFailedUserIDs(context.Background(), &sdkws.MsgData{SendID: "sender"}, wsResults, &pushTo)
	require.Equal(t, []string{"u3"}, failed)
}

func TestDefaultAllNodeHandlesPartialGatewayFailureAndEmptyConns(t *testing.T) {
	t.Setenv("RUNTIME_ENVIRONMENT", conf.KUBERNETES)

	t.Run("partial gateway RPC failure degrades to offline push only for undelivered users", func(t *testing.T) {
		failingConn := dialStubGatewayServer(t, &stubMsgGatewayServer{pushErr: errors.New("gateway pod restarting")})
		healthyConn := dialStubGateway(t, map[string]bool{"u2": true})
		disc := &stubDiscoveryConn{conns: []grpc.ClientConnInterface{failingConn, healthyConn}}

		cfg := &Config{}
		cfg.Discovery.RpcService.MessageGateway = "msgGateway"
		cfg.RpcConfig.MaxConcurrentWorkers = 2

		pusher := NewDefaultAllNode(disc, cfg)
		pushTo := []string{"sender", "u1", "u2"}
		wsResults, err := pusher.GetConnsAndOnlinePush(context.Background(), &sdkws.MsgData{SendID: "sender"}, pushTo)
		require.NoError(t, err)

		failed := pusher.GetOnlinePushFailedUserIDs(context.Background(), &sdkws.MsgData{SendID: "sender"}, wsResults, &pushTo)
		require.Equal(t, []string{"u1"}, failed)
	})

	t.Run("zero gateway connections degrades cleanly to full offline fallback without panic", func(t *testing.T) {
		disc := &stubDiscoveryConn{conns: nil}
		cfg := &Config{}
		cfg.Discovery.RpcService.MessageGateway = "msgGateway"

		pusher := NewDefaultAllNode(disc, cfg)
		pushTo := []string{"sender", "u1", "u2"}
		wsResults, err := pusher.GetConnsAndOnlinePush(context.Background(), &sdkws.MsgData{SendID: "sender"}, pushTo)
		require.NoError(t, err)
		require.Empty(t, wsResults)

		failed := pusher.GetOnlinePushFailedUserIDs(context.Background(), &sdkws.MsgData{SendID: "sender"}, wsResults, &pushTo)
		require.Equal(t, []string{"u1", "u2"}, failed)
	})
}
