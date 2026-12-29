// Package i18n holds the texts shown to the user.
package i18n

import (
	"os"
	"strings"
)

// Messages are the texts in one language. In button labels, the letter after
// an underscore is the Alt shortcut. Letters must be unique within a dialog
// and the same in every language, since the README documents them. Formats
// take their arguments in the same order in every language.
type Messages struct {
	// Widths at which the buttons of the first two dialogs share a row in
	// libadwaita's default font. Zenity stacks buttons that do not fit.
	DecisionWidth, DetailsWidth int

	AllowOnce, DenyOnce, More                  string
	AllowAlways, DenyAlways, Copy, Pause, Back string
	Pause5Minutes, Pause1Hour, Pause4Hours     string
	TitleDetails, TitleRule, TitlePause        string // after "OpenSnitch", one word
	CommandToHost, Command                     string // buttons: host; none
	ProgramToHost, Program                     string // buttons: program, host; program
	AnyProgramToHost                           string // button: host
	InPasta                                    string // program
	Summary                                    string // program, host, port, protocol
	SummaryUser                                string // user
	Details                                    string // program, host, port, protocol, command, user, PID
	Running                                    string // program; follows the helper's path
	UnknownProcess                             string
	AllowWhich, DenyWhich, PauseText           string
	Hidden                                     string // head, number of characters, tail
	Copied, CopyFailed                         string // none; error
	PausedSummary, PausedBody, ResumeNow       string // none; time; none
	ResumedSummary, ResumedBody                string
}

var English = &Messages{
	DecisionWidth: 360,
	DetailsWidth:  680,

	AllowOnce:        "_Allow once",
	DenyOnce:         "_Deny once",
	More:             "_More…",
	AllowAlways:      "_Allow always",
	DenyAlways:       "_Deny always",
	Copy:             "_Copy details",
	Pause:            "_Pause…",
	Back:             "_Back",
	Pause5Minutes:    "_5 minutes",
	Pause1Hour:       "_1 hour",
	Pause4Hours:      "_4 hours",
	TitleDetails:     "details",
	TitleRule:        "rule",
	TitlePause:       "pause",
	CommandToHost:    "This _exact command to %s only",
	Command:          "This exact _command to any host",
	ProgramToHost:    "%s _to %s only",
	Program:          "%s to _any host",
	AnyProgramToHost: "Any _program to %s",
	InPasta:          "%s in pasta",
	Summary:          "%s to\n<b>%s</b> port %d/%s",
	SummaryUser:      "User: %s",
	Details:          "%s wants to connect to\n%s port %d/%s\n\nCommand: %s\nUser: %s   PID: %d",
	Running:          " running <b>%s</b>",
	UnknownProcess:   "unknown process",
	AllowWhich:       "<b>Allow always</b> for which connections?",
	DenyWhich:        "<b>Deny always</b> for which connections?",
	PauseText: "<b>Pause OpenSnitch</b> for how long?\n\n" +
		"Until then, everything is let through without asking, including what your rules deny.",
	Hidden:         "%s [… %d characters hidden, use Copy details to see them …] %s",
	Copied:         "Copied to clipboard.",
	CopyFailed:     "Copy failed: %s",
	PausedSummary:  "OpenSnitch is paused",
	PausedBody:     "Everything is let through until %s.",
	ResumeNow:      "Resume now",
	ResumedSummary: "OpenSnitch is active again",
	ResumedBody:    "Connections without a rule are asked about.",
}

// Japanese labels put the shortcut in parentheses, as is usual on desktops.
var Japanese = &Messages{
	DecisionWidth: 440,
	DetailsWidth:  710,

	AllowOnce:        "今回のみ許可(_A)",
	DenyOnce:         "今回のみ拒否(_D)",
	More:             "詳細…(_M)",
	AllowAlways:      "常に許可(_A)",
	DenyAlways:       "常に拒否(_D)",
	Copy:             "コピー(_C)",
	Pause:            "一時停止…(_P)",
	Back:             "戻る(_B)",
	Pause5Minutes:    "_5 分",
	Pause1Hour:       "_1 時間",
	Pause4Hours:      "_4 時間",
	TitleDetails:     "詳細",
	TitleRule:        "ルール",
	TitlePause:       "一時停止",
	CommandToHost:    "同一のコマンド → %s のみ(_E)",
	Command:          "同一のコマンド → すべてのホスト(_C)",
	ProgramToHost:    "%s → %s のみ(_T)",
	Program:          "%s → すべてのホスト(_A)",
	AnyProgramToHost: "すべてのプログラム → %s(_P)",
	InPasta:          "pasta 内の %s",
	Summary:          "%s →\n<b>%s</b> ポート %d/%s",
	SummaryUser:      "ユーザー: %s",
	Details:          "%s が\n%s ポート %d/%s に接続しようとしています\n\nコマンド: %s\nユーザー: %s   PID: %d",
	Running:          "(<b>%s</b> を実行中)",
	UnknownProcess:   "不明なプロセス",
	AllowWhich:       "どの接続を<b>常に許可</b>しますか？",
	DenyWhich:        "どの接続を<b>常に拒否</b>しますか？",
	PauseText: "<b>OpenSnitch を一時停止</b>する時間を選んでください。\n\n" +
		"その間は、拒否ルールの対象も含め、すべての通信を確認なしで許可します。",
	Hidden:         "%s [… %d 文字を省略。「コピー」で全体を確認できます …] %s",
	Copied:         "クリップボードにコピーしました。",
	CopyFailed:     "コピーできませんでした: %s",
	PausedSummary:  "OpenSnitch は一時停止中です",
	PausedBody:     "%s まで、すべての通信を許可します。",
	ResumeNow:      "今すぐ再開",
	ResumedSummary: "OpenSnitch を再開しました",
	ResumedBody:    "ルールのない接続は確認します。",
}

var languages = map[string]*Messages{"en": English, "ja": Japanese}

// T is the language in use.
var T = For(os.Getenv)

// For picks the language like gettext does, from LANGUAGE, LC_ALL,
// LC_MESSAGES and LANG. English is the fallback.
func For(getenv func(string) string) *Messages {
	locale := ""
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if locale = getenv(name); locale != "" {
			break
		}
	}
	if base, _, _ := strings.Cut(locale, "."); base == "" || base == "C" || base == "POSIX" {
		return English
	}
	for _, l := range append(strings.Split(getenv("LANGUAGE"), ":"), locale) {
		if i := strings.IndexAny(l, "_.@"); i >= 0 {
			l = l[:i]
		}
		if m := languages[l]; m != nil {
			return m
		}
	}
	return English
}
