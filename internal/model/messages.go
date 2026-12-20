package model

import (
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type MessageFile struct {
	Messages []Message `json:"messages"`
}

type Message struct {
	SenderName  string      `json:"sender_name"`
	TimestampMS int64       `json:"timestamp_ms"`
	Content     string      `json:"content"`
	Photos      []MediaItem `json:"photos"`
	Videos      []MediaItem `json:"videos"`
	Files       []MediaItem `json:"files"`
	Share       *Share      `json:"share"`
}

type MediaItem struct {
	URI string `json:"uri"`
}

type Share struct {
	Link string `json:"link"`
}

type ChatOption struct {
	Folder string
	Label  string
}

type MessageRange struct {
	Start int
	End   int
}

type SearchResult struct {
	Ranges     []MessageRange
	Matches    map[int]bool
	MatchCount int
}

type MonthOption struct {
	Key   string
	Count int
}

const monthKeyLayout = "2006-01"

var chatLabelPattern = regexp.MustCompile(`[_\d]+`)

// FixFacebookText repairs Facebook JSON exports where UTF-8 bytes were encoded as U+0080..U+00FF code points.
func FixFacebookText(input string) string {
	if input == "" {
		return ""
	}
	buf := make([]byte, 0, len(input))
	for _, r := range input {
		if r >= 0x80 && r <= 0xFF {
			buf = append(buf, byte(r))
			continue
		}
		buf = utf8.AppendRune(buf, r)
	}
	return string(buf)
}

func NormalizeMessage(msg Message) Message {
	sender := FixFacebookText(msg.SenderName)
	if sender == "" {
		sender = "Tundmatu"
	}
	msg.SenderName = sender
	msg.Content = FixFacebookText(msg.Content)
	return msg
}

func FormatChatLabel(folder string) string {
	label := strings.TrimSpace(chatLabelPattern.ReplaceAllString(folder, " "))
	if label == "" {
		return folder
	}
	return label
}

func SearchMessages(messages []Message, query string, contextSize int) SearchResult {
	lowerQuery := strings.ToLower(query)
	var matchIndices []int
	matchSet := make(map[int]bool)

	for i, msg := range messages {
		link := ""
		if msg.Share != nil {
			link = msg.Share.Link
		}
		if strings.Contains(strings.ToLower(msg.Content), lowerQuery) ||
			(link != "" && strings.Contains(strings.ToLower(link), lowerQuery)) {
			matchIndices = append(matchIndices, i)
			matchSet[i] = true
		}
	}

	if len(matchIndices) == 0 {
		return SearchResult{Matches: matchSet}
	}

	total := len(messages)
	ranges := make([]MessageRange, 0, len(matchIndices))
	for _, idx := range matchIndices {
		start := max(0, idx-contextSize)
		end := min(total-1, idx+contextSize)

		if len(ranges) > 0 && start <= ranges[len(ranges)-1].End+1 {
			ranges[len(ranges)-1].End = max(ranges[len(ranges)-1].End, end)
		} else {
			ranges = append(ranges, MessageRange{Start: start, End: end})
		}
	}

	return SearchResult{
		Ranges:     ranges,
		Matches:    matchSet,
		MatchCount: len(matchIndices),
	}
}

func ListMonths(messages []Message) []MonthOption {
	if len(messages) == 0 {
		return nil
	}
	months := make([]MonthOption, 0)
	for _, msg := range messages {
		key := messageMonthKey(msg.TimestampMS)
		if len(months) > 0 && months[len(months)-1].Key == key {
			months[len(months)-1].Count++
			continue
		}
		months = append(months, MonthOption{Key: key, Count: 1})
	}
	return months
}

func FilterByMonth(messages []Message, monthKey string) []Message {
	var filtered []Message
	for _, msg := range messages {
		if messageMonthKey(msg.TimestampMS) == monthKey {
			filtered = append(filtered, msg)
		}
	}
	return filtered
}

func messageMonthKey(timestampMS int64) string {
	return time.UnixMilli(timestampMS).Format(monthKeyLayout)
}
