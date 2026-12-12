package cli

import (
	"context"
	"fmt"
	"strings"

	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/spf13/cobra"
)

// addBucketCommands 注册桶配置及桶管理命令。
func addBucketCommands(ctx context.Context, rootCmd *cobra.Command, sc *S3Cli) {
	bucketCreateCmd := &cobra.Command{
		Use:     "create-bucket <bucket> [<bucket> ...]",
		Aliases: []string{"cb"},
		Short:   "create Bucket(s)",
		Long: `create Bucket(s) usage:
* create a Bucket
	s3cli create-bucket bucket-name
* create 3 Buckets(bkt1, bkt2 and bkt3)
	s3cli create-bucket bkt1 bkt2 bkt3`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return sc.errorHandler(sc.bucketCreate(ctx, args))
		},
	}
	rootCmd.AddCommand(bucketCreateCmd)

	bucketEncryptionGetCmd := &cobra.Command{
		Use:     "get-bucket-encryption <bucket>",
		Aliases: []string{"gbe"},
		Short:   "get-bucket-encryption",
		Long: `get-bucket-encryption usage:
* get-bucket-encryption
	s3cli get-bucket-encryption bucket-name
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return sc.errorHandler(sc.bucketEncryptionGet(ctx, args[0]))
		},
	}
	rootCmd.AddCommand(bucketEncryptionGetCmd)

	bucketEncryptionPutCmd := &cobra.Command{
		Use:     "put-bucket-encryption <bucket> <algorithm>",
		Aliases: []string{"pbe"},
		Short:   "put-bucket-encryption",
		Long: `put-bucket-encryption usage:
* put-bucket-encryption
	s3cli put-bucket-encryption bucket-name AES256
`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return sc.errorHandler(sc.bucketEncryptionPut(ctx, args[0], args[1]))
		},
	}
	rootCmd.AddCommand(bucketEncryptionPutCmd)

	bucketEncryptionDeleteCmd := &cobra.Command{
		Use:     "delete-bucket-encryption <bucket>",
		Aliases: []string{"dbe"},
		Short:   "delete-bucket-encryption",
		Long: `delete-bucket-encryption usage:
* delete-bucket-encryption
	s3cli delete-bucket-encryption bucket-name
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return sc.errorHandler(sc.bucketEncryptionDelete(ctx, args[0]))
		},
	}
	rootCmd.AddCommand(bucketEncryptionDeleteCmd)

	bucketPolicyCmd := &cobra.Command{
		Use:   "policy <bucket> [policy]",
		Short: "get/set Bucket Policy",
		Long: `get/set Bucket Policy usage:
* get Bucket policy
	s3cli policy bucket-name
* set Bucket policy(json http://awspolicygen.s3.amazonaws.com/policygen.html)
	s3cli policy bucket-name '{json}'`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 1 {
				return sc.errorHandler(sc.bucketPolicyGet(ctx, args[0]))
			}
			return sc.errorHandler(sc.bucketPolicySet(ctx, args[0], args[1]))
		},
	}
	rootCmd.AddCommand(bucketPolicyCmd)

	bucketVersionCmd := &cobra.Command{
		Use:     "version <bucket/key> [arg]",
		Aliases: []string{"v"},
		Short:   "bucket versioning",
		Long: `get/set bucket versioning status usage:
* get Bucket versioning status
	s3cli version bucket-name
* enable bucket versioning
	s3cli version bucket-name Enabled
* suspend Bucket versioning
	s3cli version bucket-name Suspended
* get Object versions
	s3cli version bucket-name/key
	`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			if len(args) == 1 {
				bucket, prefix := sc.splitKeyValue(args[0], "/")
				if prefix == "" {
					return sc.errorHandler(sc.bucketVersioningGet(ctx, bucket))
				}
				return sc.errorHandler(sc.listObjectVersions(ctx, bucket, prefix))
			}

			var status string
			switch strings.ToLower(args[1]) {
			case strings.ToLower(s3.BucketVersioningStatusEnabled):
				status = s3.BucketVersioningStatusEnabled
			case strings.ToLower(s3.BucketVersioningStatusSuspended):
				status = s3.BucketVersioningStatusSuspended
			default:
				return sc.errorHandler(fmt.Errorf("invalid versioning: %v", args[1]))
			}
			return sc.errorHandler(sc.bucketVersioningSet(ctx, args[0], status))
		},
	}
	rootCmd.AddCommand(bucketVersionCmd)

	var corsDelete bool
	bucketCorsCmd := &cobra.Command{
		Use:   "cors <bucket> [arg]",
		Short: "bucket cors",
		Long: `get/delete/set bucket cors usage:
* get Bucket cors
	s3cli cors bucket-name
* delete Bucket cors
	s3cli cors bucket-name --delete
* set Bucket cors
	s3cli cors bucket-name cors.json
`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			bucket, _ := sc.splitKeyValue(args[0], "/")
			if len(args) == 1 {
				if corsDelete {
					return sc.errorHandler(sc.deleteBucketCors(ctx, bucket))
				} else {
					return sc.errorHandler(sc.getBucketCors(ctx, bucket))
				}
			} else {
				return sc.errorHandler(sc.putBucketCors(ctx, bucket, args[1]))
			}

		},
	}
	bucketCorsCmd.Flags().BoolVar(&corsDelete, "delete", false, "delete bucket cors")
	rootCmd.AddCommand(bucketCorsCmd)

	getObjectLockConfigCmd := &cobra.Command{
		Use:     "get-object-lock-configuration <bucket>",
		Aliases: []string{"golc"},
		Short:   "get-object-lock-configuration Bucket",
		Long: `get-object-lock-configuration Object usage:
* get-object-lock-configuration of a Bucket
	s3cli get-object-lock-configuration bucket
`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) (err error) {
			err = sc.getObjectLockConfig(ctx, args[0])
			return sc.errorHandler(err)
		},
	}
	rootCmd.AddCommand(getObjectLockConfigCmd)

	putObjectLockConfigCmd := &cobra.Command{
		Use:     "put-object-lock-configuration <bucket>",
		Aliases: []string{"polc"},
		Short:   "put-object-lock-configuration Bucket",
		Long: `put-object-lock-configuration Object usage:
* Enable a Bucket lock configuration
	s3cli put-object-lock-configuration bucket Enabled
* Disable a Bucket lock configuration
	s3cli put-object-lock-configuration bucket Disable
`,
		Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) (err error) {
			err = sc.putObjectLockConfig(ctx, args[0], args[1])
			return sc.errorHandler(err)
		},
	}
	rootCmd.AddCommand(putObjectLockConfigCmd)

}
