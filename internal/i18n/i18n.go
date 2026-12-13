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
	"sync":          {"同期", "Sync"},
	"diff":          {"変更を見る", "Changes"},
	"discard":       {"取り消す", "Discard"},
	"save":          {"保存", "Save"},
	"publish":       {"公開", "Publish"},
	"preview":       {"プレビュー", "Preview"},
	"preview.stop":  {"プレビューを止める", "Stop preview"},
	"status.branch": {"ブランチ: %s", "Branch: %s"},
	"status.unsaved": {
		"保存していない変更: %d ファイル", "Unsaved changes: %d file(s)"},
	"status.unpublished": {"公開していない保存: %d 件", "Unpublished saves: %d"},
	"status.clean":       {"すべて公開済み", "Everything is published"},
	"status.problems":    {"入力に問題があるため、ファイルに書き込んでいない値があります", "Some values are not written to the files because of problems"},

	// Busy states.
	"busy.sync":    {"同期しています…", "Syncing…"},
	"busy.save":    {"保存しています…", "Saving…"},
	"busy.publish": {"公開しています…", "Publishing…"},
	"busy.discard": {"取り消しています…", "Discarding…"},
	"busy.diff":    {"変更を調べています…", "Looking for changes…"},

	// Results.
	"sync.done":         {"最新の状態です", "Up to date"},
	"sync.pulled":       {"他の人の変更を %d 件取り込みました", "Took %d change(s) from others"},
	"sync.ahead":        {"公開していない保存が %d 件あります。「公開」を押すと公開されます", "%d save(s) are not published yet. Press Publish to publish them"},
	"sync.dirty":        {"保存していない変更があるため、他の人の変更は取り込んでいません。保存するか取り消してから、もう一度同期してください", "Changes from others were not taken because of unsaved changes. Save or discard them, then sync again"},
	"sync.others":       {"このアプリで扱わないファイルにも変更があります（そのままにしています）: %s", "Other files have changes too (left as they are): %s"},
	"sync.wrong_branch": {"ブランチ %s にいるため同期しません。%s に切り替えてください", "Not syncing because the branch is %s. Switch to %s"},
	"sync.fetch_error":  {"GitHub に接続できませんでした。インターネット接続とログインを確認してください", "Could not reach GitHub. Check the network and your login"},
	"sync.conflict":     {"他の人が同じ所を変えているため、取り込めませんでした。詳しい人に相談してください", "Someone else changed the same values, so their changes could not be taken. Ask for help"},
	"save.done":         {"保存しました。「公開」を押すとホームページに反映されます", "Saved. Press Publish to update the site"},
	"save.nothing":      {"保存する変更はありません", "Nothing to save"},
	"save.problems":     {"入力に問題があるので保存できません。赤く表示された所を直してください", "Cannot save because of problems. Fix the fields shown in red"},
	"save.identity":     {"保存する人の名前とメールアドレスを設定してください", "Set the name and email address of the person saving"},
	"publish.done":      {"公開しました（%d 件）。ホームページに反映されるまで数分かかります", "Published %d save(s). The site is updated in a few minutes"},
	"publish.nothing":   {"公開する保存はありません", "Nothing to publish"},
	"publish.unsaved":   {"保存していない変更があります。先に保存してください", "There are unsaved changes. Save them first"},
	"publish.conflict":  {"他の人が同じ所を変えているため、公開できませんでした。詳しい人に相談してください", "Someone else changed the same values, so publishing failed. Ask for help"},
	"discard.done":      {"保存していない変更を取り消しました", "Discarded the unsaved changes"},
	"diff.none":         {"保存していない変更はありません", "No unsaved changes"},
	"error":             {"エラー: %s", "Error: %s"},

	// Dialogs.
	"close":            {"閉じる", "Close"},
	"cancel":           {"キャンセル", "Cancel"},
	"ok":               {"OK", "OK"},
	"diff.title":       {"保存していない変更", "Unsaved changes"},
	"discard.title":    {"保存していない変更を取り消しますか？", "Discard the unsaved changes?"},
	"discard.body":     {"入力した内容は元に戻せません。", "What you entered cannot be recovered."},
	"identity.title":   {"保存する人", "Who is saving"},
	"identity.body":    {"保存の記録に残る名前とメールアドレスです（このリポジトリだけに設定します）。", "Recorded with each save, for this repository only."},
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
	"preview.started":          {"プレビューを起動しています。ブラウザが開くまでお待ちください", "Starting the preview. The browser opens when it is ready"},
	"preview.failed":           {"プレビューを起動できませんでした: %s", "Could not start the preview: %s"},
	"preview.exited":           {"プレビューが終了しました: %s", "The preview stopped: %s"},
	"preview.opened":           {"ブラウザでプレビューを開きました: %s", "Opened the preview in the browser: %s"},
	"preview.timeout":          {"プレビューが起動しません。設定のコマンドを確認してください", "The preview does not start. Check the command in the configuration"},
	"preview.none":             {"設定ファイルにプレビューのコマンドがありません", "The configuration has no preview command"},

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
