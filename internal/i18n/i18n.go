// Package i18n holds the texts of the user interface in Japanese and
// English.
package i18n

import (
	"fmt"

	"golang.org/x/text/language"
)

// Lang is a language of the user interface.
type Lang int

const (
	English Lang = iota
	Japanese
)

// FromTag returns the language for a BCP 47 tag, such as the first locale
// of the system. Languages other than Japanese get English.
func FromTag(tag language.Tag) Lang {
	if base, _ := tag.Base(); base.String() == "ja" {
		return Japanese
	}
	return English
}

// Code is the BCP 47 code of the language, as used by schema.Text.
func (l Lang) Code() string {
	if l == Japanese {
		return "ja"
	}
	return "en"
}

// T returns the text for key, formatted with args like fmt.Sprintf. An
// unknown key is returned as is, so that it shows up during development.
func (l Lang) T(key string, args ...any) string {
	m, ok := messages[key]
	if !ok {
		return key
	}
	s := m.en
	if l == Japanese && m.ja != "" {
		s = m.ja
	}
	if len(args) > 0 {
		return fmt.Sprintf(s, args...)
	}
	return s
}

type message struct{ ja, en string }

var messages = map[string]message{
	// Toolbar.
	"sync":          {"Pull", "Pull"},
	"diff":          {"Diff", "Diff"},
	"discard":       {"変更を破棄", "Discard"},
	"save":          {"Commit", "Commit"},
	"publish":       {"Push", "Push"},
	"status.branch": {"ブランチ: %s", "Branch: %s"},
	"status.unsaved": {
		"commit していない変更: %d ファイル", "Uncommitted changes: %d file(s)"},
	"status.unpublished": {"push していない commit: %d 件", "Unpushed commits: %d"},
	"status.clean":       {"すべて push 済み", "Everything is pushed"},
	"status.problems":    {"入力に問題があるため、ファイルに書き込んでいない値があります", "Some values are not written to the files because of problems"},

	// Busy states.
	"busy.sync":    {"pull しています…", "Pulling…"},
	"busy.save":    {"commit しています…", "Committing…"},
	"busy.publish": {"push しています…", "Pushing…"},
	"busy.button":  {"実行しています…", "Running…"},
	"busy.discard": {"破棄しています…", "Discarding…"},
	"busy.diff":    {"差分を調べています…", "Looking for changes…"},

	// Results.
	"sync.done":           {"最新の状態です", "Up to date"},
	"sync.pulled":         {"commit を %d 件 pull しました", "Pulled %d commit(s)"},
	"sync.ahead":          {"push していない commit が %d 件あります。「Push」を押すと GitHub に送ります", "%d commit(s) are not pushed yet. Press Push to send them to GitHub"},
	"sync.dirty":          {"commit していない変更があるため、pull していません。commit するか破棄してから「Pull」を押してください", "Not pulled because of uncommitted changes. Commit or discard them, then press Pull"},
	"button.done":         {"「%s」を実行しました", "Ran: %s"},
	"button.no_output":    {"表示する内容はありません", "Nothing to show"},
	"button.wrong_branch": {"ブランチ %s にいるため実行しません。%s に切り替えてください", "Not run because the branch is %s. Switch to %s"},
	"sync.others":         {"このアプリで扱わないファイルにも変更があります（そのままにしています）: %s", "Other files have changes too (left as they are): %s"},
	"sync.wrong_branch":   {"ブランチ %s にいるため pull しません。%s に切り替えてください", "Not pulling because the branch is %s. Switch to %s"},
	"sync.fetch_error":    {"GitHub に接続できませんでした。インターネット接続とログインを確認してください", "Could not reach GitHub. Check the network and your login"},
	"sync.conflict":       {"他の人の変更と競合（conflict）したため、pull できませんでした。詳しい人に相談してください", "Could not pull because of a conflict with the changes of someone else. Ask for help"},
	"save.done":           {"commit しました。「Push」を押すと GitHub に送ります", "Committed. Press Push to send it to GitHub"},
	"save.nothing":        {"commit する変更はありません", "Nothing to commit"},
	"save.problems":       {"入力に問題があるので commit できません。赤く表示された所を直してください", "Cannot commit because of problems. Fix the fields shown in red"},
	"save.identity":       {"commit する人の名前とメールアドレスを設定してください", "Set the name and email address of the person committing"},
	"publish.done":        {"commit を %d 件 push しました", "Pushed %d commit(s)"},
	"publish.nothing":     {"push する commit はありません", "Nothing to push"},
	"publish.unsaved":     {"commit していない変更があります。先に commit してください", "There are uncommitted changes. Commit them first"},
	"publish.conflict":    {"他の人の変更と競合（conflict）したため、push できませんでした。詳しい人に相談してください", "Could not push because of a conflict with the changes of someone else. Ask for help"},
	"discard.done":        {"commit していない変更を破棄しました", "Discarded the uncommitted changes"},
	"diff.none":           {"commit していない変更はありません", "No uncommitted changes"},
	"error":               {"エラー: %s", "Error: %s"},

	// Dialogs.
	"close":            {"閉じる", "Close"},
	"cancel":           {"キャンセル", "Cancel"},
	"ok":               {"OK", "OK"},
	"diff.title":       {"commit していない変更", "Uncommitted changes"},
	"discard.title":    {"commit していない変更を破棄しますか？", "Discard the uncommitted changes?"},
	"discard.body":     {"入力した内容は元に戻せません。", "What you entered cannot be recovered."},
	"identity.title":   {"commit する人", "Who is committing"},
	"identity.body":    {"commit に記録する名前とメールアドレスです（このリポジトリだけに設定します）。", "Recorded with each commit, for this repository only."},
	"identity.name":    {"名前", "Name"},
	"identity.email":   {"メールアドレス", "Email"},
	"identity.missing": {"名前とメールアドレスを入力してください", "Enter a name and an email address"},

	// Opening a repository.
	"open.title":               {"編集するフォルダを開く", "Open a folder to edit"},
	"open.body":                {"ホームページのリポジトリのフォルダ（%s があるフォルダ）を指定してください。", "Choose the folder of the site repository (the one with %s)."},
	"open.path":                {"フォルダ", "Folder"},
	"open.choose":              {"選ぶ…", "Choose…"},
	"open.open":                {"開く", "Open"},
	"open.not_found":           {"フォルダが見つかりません", "The folder does not exist"},
	"open.not_git":             {"git のリポジトリではありません", "Not a git repository"},
	"open.no_git":              {"git が見つかりません。git をインストールしてください", "git is not installed"},
	"open.config":              {"設定ファイルを読み込めません: %s", "Cannot read the configuration: %s"},
	"open.other":               {"別のフォルダを開く", "Open another folder"},
	"file.error":               {"このファイルは編集できません: %s", "This file cannot be edited: %s"},
	"file.problems":            {"入力に問題があります", "There are problems"},
	"form.add":                 {"＋ 追加", "+ Add"},
	"form.remove":              {"削除", "Remove"},
	"placeholder.date":         {"例: 2026-12-01", "e.g. 2026-12-01"},
	"placeholder.integer_list": {"例: 1, 3, 5", "e.g. 1, 3, 5"},
	"form.none":                {"（なし）", "(none)"},

	// Parse errors (internal/ui) and problem codes (schema).
	"parse.integer":         {"整数を入力してください", "Enter an integer"},
	"parse.date":            {"日付を 2026-12-01 の形で入力してください", "Enter a date like 2026-12-01"},
	"parse.integer_list":    {"整数をカンマで区切って入力してください（例: 1, 3, 5）", "Enter integers separated by commas (e.g. 1, 3, 5)"},
	"problem.required":      {"入力してください", "Required"},
	"problem.wrong_type":    {"値の種類が違います", "Wrong type of value"},
	"problem.not_an_option": {"選択肢から選んでください", "Choose one of the options"},
	"problem.invalid_url":   {"http:// か https:// で始まる URL を入力してください", "Enter a URL starting with http:// or https://"},
	"problem.invalid_date":  {"存在しない日付です", "Not a valid date"},
	"problem.unknown_field": {"設定にない項目です", "Not in the configuration"},
}
