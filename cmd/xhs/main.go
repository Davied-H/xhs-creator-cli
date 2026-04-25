package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"xhs-creator-cli/internal/config"
	"xhs-creator-cli/internal/login"
	"xhs-creator-cli/internal/output"
	"xhs-creator-cli/internal/signature"
	"xhs-creator-cli/internal/xhs"
)

var (
	version = "dev"
	commit  = "unknown"
)

type rootOptions struct {
	configDir string
	timeout   time.Duration
}

func main() {
	if err := newRootCmd().Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func newRootCmd() *cobra.Command {
	opts := &rootOptions{timeout: 30 * time.Second}
	cmd := &cobra.Command{
		Use:           "xhs",
		Short:         "小红书创作者平台命令行工具",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	cmd.PersistentFlags().StringVar(&opts.configDir, "config-dir", "", "配置目录，默认使用 XHS_CONFIG_DIR 或 ~/.config/xhs-creator-cli")
	cmd.PersistentFlags().DurationVar(&opts.timeout, "timeout", opts.timeout, "请求超时时间")
	cmd.AddCommand(
		newLoginCmd(opts),
		newMeCmd(opts),
		newTopicCmd(opts),
		newNoteCmd(opts),
		newUploadCmd(opts),
		newPublishCmd(opts),
		newVersionCmd(),
	)
	return cmd
}

func newVersionCmd() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "version",
		Short: "显示 xhs 版本",
		RunE: func(cmd *cobra.Command, args []string) error {
			info := struct {
				Version string `json:"version"`
				Commit  string `json:"commit"`
			}{Version: version, Commit: commit}
			if asJSON {
				return output.JSON(cmd.OutOrStdout(), info)
			}
			return output.Text(cmd.OutOrStdout(), "xhs %s (%s)\n", version, commit)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newLoginCmd(opts *rootOptions) *cobra.Command {
	var headless bool
	cmd := &cobra.Command{
		Use:   "login",
		Short: "打开浏览器登录小红书创作者平台",
		RunE: func(cmd *cobra.Command, args []string) error {
			ctx, cancel := context.WithTimeout(cmd.Context(), 10*time.Minute)
			defer cancel()
			info, err := login.Run(ctx, login.Options{
				ConfigDir: opts.configDir,
				Headless:  headless,
				Timeout:   10 * time.Minute,
				Stdout:    cmd.ErrOrStderr(),
			})
			if err != nil {
				return err
			}
			return output.JSON(cmd.OutOrStdout(), info)
		},
	}
	cmd.Flags().BoolVar(&headless, "headless", false, "使用无头浏览器登录")
	return cmd
}

func newMeCmd(opts *rootOptions) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "me",
		Short: "显示当前创作者账号",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, closeFn, err := makeClient(cmd.Context(), opts, false)
			if err != nil {
				return err
			}
			defer closeFn()
			ctx, cancel := commandContext(cmd, opts)
			defer cancel()
			me, err := client.Me(ctx)
			if err != nil {
				return err
			}
			if asJSON {
				return output.JSON(cmd.OutOrStdout(), me)
			}
			return output.Table(cmd.OutOrStdout(), []string{"NAME", "ROLE", "PERMISSIONS", "RED_ID"}, [][]string{{
				firstNonEmpty(me.Data.UserName, me.Data.Nickname),
				me.Data.Role,
				strconv.Itoa(me.Data.PermissionCount),
				me.Data.RedID,
			}})
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newTopicCmd(opts *rootOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "topic",
		Short: "话题搜索和推荐",
	}
	cmd.AddCommand(newTopicSearchCmd(opts), newTopicSuggestCmd(opts))
	return cmd
}

func newTopicSearchCmd(opts *rootOptions) *cobra.Command {
	var title string
	var content string
	var limit int
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "search <keyword>",
		Short: "搜索小红书话题",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if limit <= 0 {
				return fmt.Errorf("--limit 必须大于 0")
			}
			client, closeFn, err := makeClient(cmd.Context(), opts, true)
			if err != nil {
				return err
			}
			defer closeFn()
			ctx, cancel := commandContext(cmd, opts)
			defer cancel()
			res, err := client.TopicSearch(ctx, args[0], title, content, limit)
			if err != nil {
				return err
			}
			if asJSON {
				return output.JSON(cmd.OutOrStdout(), res)
			}
			rows := make([][]string, 0, len(res.Topics))
			for _, topic := range res.Topics {
				rows = append(rows, []string{topic.ID, topic.Name, firstNonEmpty(topic.DiscussNumDesc, topic.ViewNumText)})
			}
			return output.Table(cmd.OutOrStdout(), []string{"ID", "NAME", "VIEWS"}, rows)
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "上下文标题，用于搜索召回")
	cmd.Flags().StringVar(&content, "content", "", "上下文正文，用于搜索召回")
	cmd.Flags().IntVar(&limit, "limit", 20, "返回数量")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newTopicSuggestCmd(opts *rootOptions) *cobra.Command {
	var title string
	var content string
	var images []string
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "suggest",
		Short: "基于标题、正文和图片推荐话题",
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(title) == "" {
				return fmt.Errorf("--title 不能为空")
			}
			if strings.TrimSpace(content) == "" {
				return fmt.Errorf("--content 不能为空")
			}
			if len(images) == 0 {
				return fmt.Errorf("至少需要一个 --image")
			}
			client, closeFn, err := makeClient(cmd.Context(), opts, true)
			if err != nil {
				return err
			}
			defer closeFn()
			ctx, cancel := commandContext(cmd, opts)
			defer cancel()
			uploads, err := client.UploadImages(ctx, images)
			if err != nil {
				return err
			}
			res, err := client.TopicSuggest(ctx, title, content, uploads)
			if err != nil {
				return err
			}
			if asJSON {
				return output.JSON(cmd.OutOrStdout(), struct {
					UploadedImages []xhs.ImageUploadResult `json:"uploadedImages"`
					*xhs.TopicSearchResponse
				}{UploadedImages: uploads, TopicSearchResponse: res})
			}
			rows := make([][]string, 0, len(res.Topics))
			for _, topic := range res.Topics {
				rows = append(rows, []string{topic.ID, topic.Name, firstNonEmpty(topic.DiscussNumDesc, topic.ViewNumText)})
			}
			return output.Table(cmd.OutOrStdout(), []string{"ID", "NAME", "VIEWS"}, rows)
		},
	}
	cmd.Flags().StringVar(&title, "title", "", "标题")
	cmd.Flags().StringVar(&content, "content", "", "正文")
	cmd.Flags().StringArrayVar(&images, "image", nil, "图片路径，可重复")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newNoteCmd(opts *rootOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "note",
		Short: "笔记管理",
	}
	cmd.AddCommand(newNoteListCmd(opts))
	return cmd
}

func newNoteListCmd(opts *rootOptions) *cobra.Command {
	var page int
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "list",
		Short: "列出已发布笔记",
		RunE: func(cmd *cobra.Command, args []string) error {
			client, closeFn, err := makeClient(cmd.Context(), opts, true)
			if err != nil {
				return err
			}
			defer closeFn()
			ctx, cancel := commandContext(cmd, opts)
			defer cancel()
			res, err := client.NoteList(ctx, page)
			if err != nil {
				return err
			}
			if asJSON {
				return output.JSON(cmd.OutOrStdout(), res)
			}
			rows := make([][]string, 0, len(res.Data.Notes))
			for _, note := range res.Data.Notes {
				rows = append(rows, []string{
					note.ID,
					note.Title,
					note.Type,
					note.Time,
					strconv.Itoa(note.ViewCount),
					strconv.Itoa(note.Likes),
				})
			}
			return output.Table(cmd.OutOrStdout(), []string{"ID", "TITLE", "TYPE", "TIME", "VIEWS", "LIKES"}, rows)
		},
	}
	cmd.Flags().IntVar(&page, "page", 0, "页码，从 0 开始")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newUploadCmd(opts *rootOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "upload",
		Short: "素材上传",
	}
	cmd.AddCommand(newUploadImageCmd(opts))
	return cmd
}

func newUploadImageCmd(opts *rootOptions) *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "image <path...>",
		Short: "上传图片并返回 spectrum file id",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			client, closeFn, err := makeClient(cmd.Context(), opts, true)
			if err != nil {
				return err
			}
			defer closeFn()
			ctx, cancel := commandContext(cmd, opts)
			defer cancel()
			res, err := client.UploadImages(ctx, args)
			if err != nil {
				return err
			}
			if asJSON {
				return output.JSON(cmd.OutOrStdout(), res)
			}
			rows := make([][]string, 0, len(res))
			for _, image := range res {
				rows = append(rows, []string{
					image.Path,
					image.FileID,
					strconv.Itoa(image.Width),
					strconv.Itoa(image.Height),
					image.MIMEType,
				})
			}
			return output.Table(cmd.OutOrStdout(), []string{"PATH", "FILE_ID", "WIDTH", "HEIGHT", "MIME"}, rows)
		},
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newPublishCmd(opts *rootOptions) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "publish",
		Short: "发布图文笔记",
	}
	cmd.AddCommand(newPublishImageCmd(opts), newPublishFromFileCmd(opts))
	return cmd
}

func newPublishImageCmd(opts *rootOptions) *cobra.Command {
	var manifest xhs.Manifest
	var topicIDs []string
	var confirm bool
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "image",
		Short: "发布图文笔记；不带 --confirm 时只输出预览",
		RunE: func(cmd *cobra.Command, args []string) error {
			parsedTopicIDs, err := parseTopicIDFlags(topicIDs)
			if err != nil {
				return err
			}
			manifest.TopicIDs = append(manifest.TopicIDs, parsedTopicIDs...)
			if !confirm {
				preview, err := manifest.Preview()
				if err != nil {
					return err
				}
				if asJSON {
					return output.JSON(cmd.OutOrStdout(), preview)
				}
				return printPublishPreview(cmd, preview)
			}
			client, closeFn, err := makeClient(cmd.Context(), opts, true)
			if err != nil {
				return err
			}
			defer closeFn()
			ctx, cancel := commandContext(cmd, opts)
			defer cancel()
			res, err := client.PublishImage(ctx, manifest)
			if err != nil {
				return err
			}
			if asJSON {
				return output.JSON(cmd.OutOrStdout(), res)
			}
			return output.Table(cmd.OutOrStdout(), []string{"NOTE_ID", "SHARE_LINK", "SCORE"}, [][]string{{
				res.NoteID,
				res.ShareLink,
				strconv.Itoa(res.Score),
			}})
		},
	}
	cmd.Flags().StringVar(&manifest.Title, "title", "", "标题")
	cmd.Flags().StringVar(&manifest.Content, "content", "", "正文")
	cmd.Flags().StringArrayVar(&manifest.Images, "image", nil, "图片路径，可重复")
	cmd.Flags().StringArrayVar(&manifest.Topics, "topic", nil, "话题名，可重复；必须精确匹配搜索结果")
	cmd.Flags().StringArrayVar(&topicIDs, "topic-id", nil, "已知话题，格式 id:name，可重复")
	cmd.Flags().BoolVar(&confirm, "confirm", false, "确认执行真实上传和发布")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func newPublishFromFileCmd(opts *rootOptions) *cobra.Command {
	var confirm bool
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "from-file <manifest.json>",
		Short: "从 manifest JSON 发布图文笔记；不带 --confirm 时只输出预览",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			manifest, err := xhs.LoadManifest(args[0])
			if err != nil {
				return err
			}
			if !confirm {
				preview, err := manifest.Preview()
				if err != nil {
					return err
				}
				if asJSON {
					return output.JSON(cmd.OutOrStdout(), preview)
				}
				return printPublishPreview(cmd, preview)
			}
			client, closeFn, err := makeClient(cmd.Context(), opts, true)
			if err != nil {
				return err
			}
			defer closeFn()
			ctx, cancel := commandContext(cmd, opts)
			defer cancel()
			res, err := client.PublishImage(ctx, *manifest)
			if err != nil {
				return err
			}
			if asJSON {
				return output.JSON(cmd.OutOrStdout(), res)
			}
			return output.Table(cmd.OutOrStdout(), []string{"NOTE_ID", "SHARE_LINK", "SCORE"}, [][]string{{
				res.NoteID,
				res.ShareLink,
				strconv.Itoa(res.Score),
			}})
		},
	}
	cmd.Flags().BoolVar(&confirm, "confirm", false, "确认执行真实上传和发布")
	cmd.Flags().BoolVar(&asJSON, "json", false, "输出 JSON")
	return cmd
}

func makeClient(ctx context.Context, opts *rootOptions, signed bool) (*xhs.Client, func(), error) {
	paths, err := config.Resolve(opts.configDir)
	if err != nil {
		return nil, nil, err
	}
	storageStatePath, _, err := config.ExistingStorageState(paths)
	if err != nil {
		return nil, nil, err
	}
	state, err := config.LoadStorageState(storageStatePath)
	if err != nil {
		return nil, nil, err
	}
	var signer *signature.Runtime
	closeFn := func() {}
	if signed {
		signCtx, cancel := context.WithTimeout(ctx, maxDuration(opts.timeout, 45*time.Second))
		defer cancel()
		signer, err = signature.New(signCtx, signature.Options{
			ConfigDir:        paths.ConfigDir,
			ProfileDir:       paths.ProfileDir,
			StorageStatePath: storageStatePath,
			Headless:         signature.HeadlessFromEnv(true),
			Timeout:          maxDuration(opts.timeout, 45*time.Second),
		})
		if err != nil {
			return nil, nil, err
		}
		closeFn = func() { _ = signer.Close() }
	}
	client, err := xhs.NewClient(state, signer, opts.timeout)
	if err != nil {
		closeFn()
		return nil, nil, err
	}
	return client, closeFn, nil
}

func commandContext(cmd *cobra.Command, opts *rootOptions) (context.Context, context.CancelFunc) {
	timeout := opts.timeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return context.WithTimeout(cmd.Context(), timeout)
}

func printPublishPreview(cmd *cobra.Command, preview *xhs.PublishPreview) error {
	if err := output.Text(cmd.OutOrStdout(), "PREVIEW: 未传 --confirm，不会上传或发布。\n"); err != nil {
		return err
	}
	rows := [][]string{
		{"TITLE", preview.Title},
		{"IMAGES", strconv.Itoa(len(preview.Images))},
		{"TOPICS", strings.Join(preview.Topics, ", ")},
		{"TOPIC_IDS", strconv.Itoa(len(preview.TopicIDs))},
		{"VISIBILITY", preview.Visibility},
	}
	return output.Table(cmd.OutOrStdout(), []string{"FIELD", "VALUE"}, rows)
}

func parseTopicIDFlags(values []string) ([]xhs.ManifestTopic, error) {
	out := make([]xhs.ManifestTopic, 0, len(values))
	for _, value := range values {
		parts := strings.SplitN(value, ":", 2)
		if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" || strings.TrimSpace(parts[1]) == "" {
			return nil, fmt.Errorf("--topic-id 格式必须是 id:name")
		}
		out = append(out, xhs.ManifestTopic{ID: strings.TrimSpace(parts[0]), Name: strings.TrimSpace(parts[1])})
	}
	return out, nil
}

func maxDuration(left, right time.Duration) time.Duration {
	if left > right {
		return left
	}
	return right
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}

func init() {
	// Make relative manifest image paths resolve predictably from the current shell.
	if cwd, err := os.Getwd(); err == nil {
		_ = filepath.Clean(cwd)
	}
}
