package cli

import (
	"context"
	"time"

	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/spf13/cobra"

	"s3cli/internal/config"
)

// Execute 注册命令、加载配置并执行用户选择的操作。
func Execute(ctx context.Context, version string) error {
	sc := S3Cli{}
	configPath := config.DefaultPath
	var rootCmd = &cobra.Command{
		Use:   "s3cli",
		Short: "s3cli",
		Long: `Home:
	github.com/shvc/s3cli
Config:
	Reads ./s3cli.conf when present. Use --config to select a different file.
	Explicit flags take precedence over file values.
EnvVar:
	S3_ENDPOINT=http://host:port (used when no endpoint is configured)
	AWS_PROFILE=profile          (only read if flag --profile is not set)
	AWS_ACCESS_KEY_ID=ak         (used when no access key is configured)
	AWS_ACCESS_KEY=ak            (only read if AWS_ACCESS_KEY_ID is not set)
	AWS_SECRET_ACCESS_KEY=sk     (used when no secret key is configured)
	AWS_SECRET_KEY=sk            (only read if AWS_SECRET_ACCESS_KEY is not set)
	AWS_SESSION_TOKEN=token      (used when no session token is configured)
	`,
		Version: version,
		Hidden:  true,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			if err := config.Load(cmd.Root(), configPath); err != nil {
				return err
			}
			var err error
			sc.Client, err = newS3Client(&sc)
			return err
		},
	}
	rootCmd.PersistentFlags().StringVar(&configPath, config.PathFlag, config.DefaultPath, "path to the s3cli configuration file")
	rootCmd.PersistentFlags().IntVarP(&sc.debug, "debug", "", 0, "show SDK debug log")
	rootCmd.PersistentFlags().StringVarP(&sc.output, "output", "o", outputSimple, "output format(verbose,simple,json,line)")
	rootCmd.PersistentFlags().BoolVarP(&sc.presign, "presign", "", false, "presign Request and exit")
	rootCmd.PersistentFlags().DurationVarP(&sc.presignExp, "presign-exp", "", 24*time.Hour, "presign Request expiration duration")
	rootCmd.PersistentFlags().StringVarP(&sc.endpoint, "endpoint", "e", "", "S3 endpoint(http://host:port)")
	rootCmd.PersistentFlags().StringVarP(&sc.profile, "profile", "p", "", "profile in credentials file")
	rootCmd.PersistentFlags().StringVarP(&sc.region, "region", "R", s3.BucketLocationConstraintCnNorth1, "S3 region")
	rootCmd.PersistentFlags().StringVarP(&sc.accessKey, "ak", "a", "", "S3 Access Key(only read if profile not set)")
	rootCmd.PersistentFlags().StringVarP(&sc.secretKey, "sk", "s", "", "S3 Secret Key(only read if profile not set)")
	rootCmd.PersistentFlags().StringVarP(&sc.tokenKey, "tk", "", "", "S3 session token")
	rootCmd.PersistentFlags().BoolVarP(&virtualHostStyle, "vhost-style", "", false, "enable virtual host style(disable path-style)")
	rootCmd.PersistentFlags().BoolVarP(&httpKeepAlive, "http-keep-alive", "", false, "enable http Keep-Alive")
	rootCmd.PersistentFlags().BoolVarP(&v2Sign, "v2sign", "", false, "Use S3 signature v2")
	rootCmd.PersistentFlags().BoolVarP(&noProxy, "noproxy", "", false, "disable http proxy")
	rootCmd.PersistentFlags().BoolVarP(&disableContentMd5Validate, "no-md5-validate", "", false, "disable content md5 validate(header Content-Md5)")
	rootCmd.PersistentFlags().BoolVarP(&cleanURI, "clean-uri", "", false, "clean the URL path when making S3 rest requests")
	rootCmd.PersistentFlags().IntVarP(&dialTimeout, "dial-timeout", "", defaultDialTimeout, "http dial timeout in seconds")
	rootCmd.PersistentFlags().IntVarP(&responseHeaderTimeout, "response-header-timeout", "", defaultResponseHeaderTimeout, "http response header timeout in seconds")
	rootCmd.PersistentFlags().StringArrayVarP(&sc.header, "header", "H", nil, "Pass custom header(s) to server(format Key:Value)")
	rootCmd.PersistentFlags().StringArrayVarP(&sc.query, "query", "Q", nil, "Pass custom query parameter(s) to server(format Key=Value)")
	rootCmd.PersistentFlags().BoolVarP(&insecureSkipVerify, "insecure", "k", false, "Skip TLS certificate verification (WARNING: vulnerable to MITM attacks)")
	rootCmd.PersistentFlags().IntVar(&retryNum, "retry", retryNum, "retry number")

	addBucketCommands(ctx, rootCmd, &sc)
	addObjectCommands(ctx, rootCmd, &sc)
	addMultipartCommands(ctx, rootCmd, &sc)
	addQuotaCommands(rootCmd, &sc)
	return rootCmd.ExecuteContext(ctx)
}
