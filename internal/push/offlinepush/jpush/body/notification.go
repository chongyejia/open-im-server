// Copyright © 2023 OpenIM. All rights reserved.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package body

import (
	"strings"

	"github.com/openimsdk/open-im-server/v3/internal/push/offlinepush/options"
	"github.com/openimsdk/open-im-server/v3/pkg/common/config"
)

type Notification struct {
	Alert   string   `json:"alert,omitempty"`
	Android *Android `json:"android,omitempty"`
	IOS     *Ios     `json:"ios,omitempty"`
}

type Android struct {
	Alert  string `json:"alert,omitempty"`
	Title  string `json:"title,omitempty"`
	Intent struct {
		URL string `json:"url,omitempty"`
	} `json:"intent,omitempty"`
	Extras map[string]string `json:"extras,omitempty"`
}
type Ios struct {
	Alert          IosAlert          `json:"alert,omitempty"`
	Sound          string            `json:"sound,omitempty"`
	Badge          string            `json:"badge,omitempty"`
	Extras         map[string]string `json:"extras,omitempty"`
	MutableContent bool              `json:"mutable-content"`
}

type IosAlert struct {
	Title string `json:"title,omitempty"`
	Body  string `json:"body,omitempty"`
}

type Notification3rd struct {
	Android *Android `json:"android,omitempty"`
	IOS     *Ios     `json:"ios,omitempty"`
}

func (n *Notification) ensureAndroid() *Android {
	if n.Android == nil {
		n.Android = &Android{}
	}
	return n.Android
}

func (n *Notification) ensureIOS() *Ios {
	if n.IOS == nil {
		n.IOS = &Ios{}
	}
	return n.IOS
}

func (n *Notification) SetAndroidAlert(alert string, title string) {
	n.Alert = alert
	android := n.ensureAndroid()
	android.Alert = alert
	android.Title = normalizeAndroidNotificationTitle(title, alert)
}

func (n *Notification) SetIOSAlert(alert string, title string, opts *options.Opts) {
	n.Alert = alert
	ios := n.ensureIOS()
	ios.Alert.Title = normalizeNotificationTitle(title, alert)
	ios.Alert.Body = alert
	if opts != nil {
		ios.Sound = opts.IOSPushSound
		if opts.IOSBadgeCount {
			ios.Badge = "+1"
		}
	}
}

func (n *Notification) SetAndroidExtras(extras map[string]string) {
	n.ensureAndroid().Extras = extras
}

func (n *Notification) SetIOSExtras(extras map[string]string) {
	n.ensureIOS().Extras = extras
}

func (n *Notification) SetAlert(alert string, title string, opts *options.Opts) {
	n.SetAndroidAlert(alert, title)
	n.SetIOSAlert(alert, title, opts)
}

func (n *Notification) SetExtras(extras map[string]string) {
	n.SetIOSExtras(extras)
	n.SetAndroidExtras(extras)
}

func (n *Notification) SetAndroidIntent(pushConf *config.Push) {
	if pushConf != nil {
		n.ensureAndroid().Intent.URL = pushConf.JPush.PushIntent
	}
}

func (n *Notification) IOSEnableMutableContent() {
	n.ensureIOS().MutableContent = true
}

func (n *Notification3rd) SetAndroid(alert string, title string, extras map[string]string, pushConf *config.Push) {
	android := Android{
		Alert:  alert,
		Title:  normalizeAndroidNotificationTitle(title, alert),
		Extras: extras,
	}
	if pushConf != nil {
		android.Intent.URL = pushConf.JPush.PushIntent
	}
	n.Android = &android
}

func normalizeAndroidNotificationTitle(title string, alert string) string {
	normalized := normalizeNotificationTitle(title, alert)
	if normalized == "" {
		return "宠业家"
	}
	return normalized
}

func normalizeNotificationTitle(title string, alert string) string {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" || trimmed == strings.TrimSpace(alert) {
		return ""
	}
	if strings.HasPrefix(trimmed, "[") && strings.HasSuffix(trimmed, "]") {
		return ""
	}
	return trimmed
}
