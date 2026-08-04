package app

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/bloom-and-co/slack-watch/internal/slackapi"
)

const (
	maxMessageRunes = 40000
	maxMessageBytes = maxMessageRunes * utf8.UTFMax
)

var slackTimestampPattern = regexp.MustCompile(`^[0-9]+\.[0-9]+$`)

type writeResult struct {
	OK        bool   `json:"ok"`
	Operation string `json:"operation"`
	ChannelID string `json:"channel_id"`
	ThreadTS  string `json:"thread_ts,omitempty"`
	TS        string `json:"ts"`
	Name      string `json:"name,omitempty"`
	FileID    string `json:"file_id,omitempty"`
}

type writeErrorEnvelope struct {
	OK    bool             `json:"ok"`
	Error writeErrorDetail `json:"error"`
}

type writeErrorDetail struct {
	Code      string `json:"code"`
	Message   string `json:"message"`
	Partial   bool   `json:"partial"`
	Operation string `json:"operation,omitempty"`
	ChannelID string `json:"channel_id,omitempty"`
	ThreadTS  string `json:"thread_ts,omitempty"`
	TS        string `json:"ts,omitempty"`
	Name      string `json:"name,omitempty"`
	FileID    string `json:"file_id,omitempty"`
}

type imageInput struct {
	file        *os.File
	filename    string
	contentType string
	size        int64
}

func runMessageWrite(ctx context.Context, cfg Config, client SlackClient, env Env, stdout io.Writer, stderr io.Writer, operation string, args []string) int {
	flags := flag.NewFlagSet(operation, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	channel := flags.String("channel", "", "")
	threadTS := flags.String("thread-ts", "", "")
	textValue := flags.String("text", "", "")
	textFile := flags.String("text-file", "", "")
	imagePath := flags.String("image", "", "")
	if err := flags.Parse(args); err != nil || flags.NArg() != 0 {
		return writeFailure(stderr, ExitUsage, "usage_error", "Invalid command arguments", false, "")
	}
	if strings.TrimSpace(*channel) == "" || (*textValue == "") == (*textFile == "") {
		return writeFailure(stderr, ExitUsage, "usage_error", "Exactly one text source and a channel are required", false, "")
	}
	if operation == "reply" && strings.TrimSpace(*threadTS) == "" {
		return writeFailure(stderr, ExitUsage, "usage_error", "A thread root timestamp is required", false, "")
	}
	if operation == "reply" && !validSlackTimestamp(*threadTS) {
		return writeFailure(stderr, ExitUsage, "invalid_timestamp", "Timestamp must use Slack's seconds.fraction format", false, "")
	}
	if operation == "post" && strings.TrimSpace(*threadTS) != "" {
		return writeFailure(stderr, ExitUsage, "usage_error", "A thread timestamp is valid only for reply", false, "")
	}

	stdin := cfg.Stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	text, err := readMessageText(*textValue, *textFile, stdin)
	if err != nil {
		return writeFailure(stderr, ExitUsage, "invalid_text", "Text must be nonempty UTF-8 and at most 40000 characters", false, "")
	}

	var image *imageInput
	if *imagePath != "" {
		image, err = openImage(*imagePath)
		if err != nil {
			return writeFailure(stderr, ExitUsage, "invalid_image", "Image must be a regular PNG, JPEG, or GIF file", false, "")
		}
		defer image.close()
	}

	botToken, ok := writeBotToken(env, stderr)
	if !ok {
		return ExitConfig
	}
	channelID, err := resolveAccessibleChannel(ctx, client, botToken, *channel)
	if err != nil {
		return writeFailure(stderr, ExitAuthPermissions, "channel_preflight_failed", "Channel is unavailable or the bot is not a member", false, "")
	}
	writer, ok := client.(slackapi.MessageWriter)
	if !ok {
		return writeFailure(stderr, ExitInternal, "unsupported_client", "Slack client does not support write operations", false, "")
	}

	fileID := ""
	if image != nil {
		fileID, err = writer.UploadImage(ctx, botToken, image.filename, image.contentType, image.size, image.file)
		if err != nil {
			return writeSlackError(stderr, err, writeResult{
				Operation: operation, ChannelID: channelID, ThreadTS: strings.TrimSpace(*threadTS), FileID: fileID,
			})
		}
	}
	request := slackapi.MessageRequest{
		ChannelID:   channelID,
		Text:        text,
		ImageFileID: fileID,
	}
	if operation == "reply" {
		request.ThreadTS = strings.TrimSpace(*threadTS)
	}
	result, err := writer.PostMessage(ctx, botToken, request)
	if err != nil {
		return writeSlackError(stderr, err, writeResult{
			Operation: operation, ChannelID: channelID, ThreadTS: request.ThreadTS, FileID: fileID,
		})
	}
	output := writeResult{
		OK: true, Operation: operation, ChannelID: result.ChannelID,
		ThreadTS: request.ThreadTS, TS: result.TS, FileID: fileID,
	}
	if err := json.NewEncoder(stdout).Encode(output); err != nil {
		return writeFailureWithResult(stderr, ExitInternal, "result_write_failed", "Slack write succeeded but its result could not be written", output)
	}
	return ExitOK
}

func runReaction(ctx context.Context, client SlackClient, env Env, stdout io.Writer, stderr io.Writer, args []string) int {
	if len(args) == 0 || (args[0] != "add" && args[0] != "remove") {
		return writeFailure(stderr, ExitUsage, "usage_error", "Reaction operation must be add or remove", false, "")
	}
	operation := args[0]
	flags := flag.NewFlagSet("reaction "+operation, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	channel := flags.String("channel", "", "")
	ts := flags.String("ts", "", "")
	name := flags.String("name", "", "")
	if err := flags.Parse(args[1:]); err != nil || flags.NArg() != 0 ||
		strings.TrimSpace(*channel) == "" || strings.TrimSpace(*ts) == "" || strings.TrimSpace(*name) == "" {
		return writeFailure(stderr, ExitUsage, "usage_error", "Reaction requires channel, timestamp, and name", false, "")
	}
	if !validSlackTimestamp(*ts) {
		return writeFailure(stderr, ExitUsage, "invalid_timestamp", "Timestamp must use Slack's seconds.fraction format", false, "")
	}
	botToken, ok := writeBotToken(env, stderr)
	if !ok {
		return ExitConfig
	}
	channelID, err := resolveAccessibleChannel(ctx, client, botToken, *channel)
	if err != nil {
		return writeFailure(stderr, ExitAuthPermissions, "channel_preflight_failed", "Channel is unavailable or the bot is not a member", false, "")
	}
	writer, ok := client.(slackapi.MessageWriter)
	if !ok {
		return writeFailure(stderr, ExitInternal, "unsupported_client", "Slack client does not support write operations", false, "")
	}
	request := slackapi.ReactionRequest{ChannelID: channelID, TS: strings.TrimSpace(*ts), Name: strings.TrimSpace(*name)}
	if operation == "add" {
		err = writer.AddReaction(ctx, botToken, request)
	} else {
		err = writer.RemoveReaction(ctx, botToken, request)
	}
	if err != nil {
		return writeSlackError(stderr, err, writeResult{
			Operation: "reaction." + operation, ChannelID: channelID,
			TS: request.TS, Name: request.Name,
		})
	}
	output := writeResult{
		OK: true, Operation: "reaction." + operation, ChannelID: channelID,
		TS: request.TS, Name: request.Name,
	}
	if err := json.NewEncoder(stdout).Encode(output); err != nil {
		return writeFailureWithResult(stderr, ExitInternal, "result_write_failed", "Slack write succeeded but its result could not be written", output)
	}
	return ExitOK
}

func readMessageText(value string, filename string, stdin io.Reader) (string, error) {
	if filename == "" {
		return validateMessageText(value)
	}
	var reader io.Reader = stdin
	var file *os.File
	if filename != "-" {
		var err error
		file, err = os.Open(filename)
		if err != nil {
			return "", err
		}
		defer file.Close()
		reader = file
	}
	data, err := io.ReadAll(io.LimitReader(reader, maxMessageBytes+1))
	if err != nil || len(data) > maxMessageBytes {
		return "", errors.New("text read failed")
	}
	return validateMessageText(string(data))
}

func validateMessageText(value string) (string, error) {
	if value == "" || !utf8.ValidString(value) || utf8.RuneCountInString(value) > maxMessageRunes {
		return "", errors.New("invalid text")
	}
	return value, nil
}

func validSlackTimestamp(value string) bool {
	return slackTimestampPattern.MatchString(strings.TrimSpace(value))
}

func openImage(filename string) (*imageInput, error) {
	info, err := os.Lstat(filename)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("image is not a regular file")
	}
	source, err := os.Open(filename)
	if err != nil {
		return nil, err
	}
	defer source.Close()
	openedInfo, err := source.Stat()
	if err != nil || !openedInfo.Mode().IsRegular() || !os.SameFile(info, openedInfo) || openedInfo.Size() == 0 {
		return nil, errors.New("image changed or is empty")
	}

	snapshot, err := os.CreateTemp("", "slack-watch-image-*")
	if err != nil {
		return nil, err
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = snapshot.Close()
			_ = os.Remove(snapshot.Name())
		}
	}()
	copied, err := io.Copy(snapshot, io.LimitReader(source, openedInfo.Size()+1))
	if err != nil || copied != openedInfo.Size() {
		return nil, errors.New("image changed while reading")
	}
	if _, err := snapshot.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	header := make([]byte, 512)
	n, err := io.ReadFull(snapshot, header)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		return nil, err
	}
	contentType := http.DetectContentType(header[:n])
	if contentType != "image/png" && contentType != "image/jpeg" && contentType != "image/gif" {
		return nil, errors.New("unsupported image type")
	}
	if _, err := snapshot.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	if err := decodeImage(snapshot, contentType); err != nil {
		return nil, errors.New("invalid image content")
	}
	if _, err := snapshot.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	cleanup = false
	return &imageInput{file: snapshot, filename: filepath.Base(filename), contentType: contentType, size: copied}, nil
}

func decodeImage(reader io.Reader, contentType string) error {
	switch contentType {
	case "image/png":
		_, err := png.Decode(reader)
		return err
	case "image/jpeg":
		_, err := jpeg.Decode(reader)
		return err
	case "image/gif":
		_, err := gif.Decode(reader)
		return err
	default:
		return errors.New("unsupported image type")
	}
}

func (i *imageInput) close() {
	name := i.file.Name()
	_ = i.file.Close()
	_ = os.Remove(name)
}

func writeBotToken(env Env, stderr io.Writer) (string, bool) {
	token := env.Getenv("SLACK_BOT_TOKEN")
	if token == "" {
		writeFailure(stderr, ExitConfig, "missing_bot_token", "SLACK_BOT_TOKEN is required", false, "")
		return "", false
	}
	return token, true
}

func writeSlackError(stderr io.Writer, err error, context writeResult) int {
	code := "slack_request_failed"
	var apiErr *slackapi.APIError
	if errors.As(err, &apiErr) && apiErr.Code != "" {
		code = apiErr.Code
	}
	partial := context.FileID != ""
	var outcomeErr *slackapi.OutcomeError
	if errors.As(err, &outcomeErr) {
		partial = true
		if context.FileID == "" {
			context.FileID = outcomeErr.FileID
		}
	}
	if !partial {
		context = writeResult{}
	}
	return writeFailureWithContext(stderr, ExitAuthPermissions, code, "Slack rejected or could not complete the write operation", partial, context)
}

func writeFailure(stderr io.Writer, exitCode int, code string, message string, partial bool, fileID string) int {
	return writeFailureWithContext(stderr, exitCode, code, message, partial, writeResult{FileID: fileID})
}

func writeFailureWithResult(stderr io.Writer, exitCode int, code string, message string, result writeResult) int {
	return writeFailureWithContext(stderr, exitCode, code, message, true, result)
}

func writeFailureWithContext(stderr io.Writer, exitCode int, code string, message string, partial bool, result writeResult) int {
	payload := writeErrorEnvelope{
		OK: false,
		Error: writeErrorDetail{
			Code: code, Message: message, Partial: partial,
			Operation: result.Operation, ChannelID: result.ChannelID, ThreadTS: result.ThreadTS,
			TS: result.TS, Name: result.Name, FileID: result.FileID,
		},
	}
	_ = json.NewEncoder(stderr).Encode(payload)
	return exitCode
}
