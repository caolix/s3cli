package cli

import (
	"context"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"strconv"

	"github.com/aws/aws-sdk-go/service/s3/s3manager"
	"github.com/spf13/cobra"
)

// addMultipartCommands 注册分段上传相关命令。
func addMultipartCommands(ctx context.Context, rootCmd *cobra.Command, sc *S3Cli) {
	var objectMetadata []string
	var objectContentType string
	mpuCreateCmd := &cobra.Command{
		Use:     "mpu-init <bucket/key>",
		Short:   "init(create) a MPU request",
		Aliases: []string{"mi"},
		Long: `create a multiPartUpload request usage:
* init(create) a MPU request
	s3cli mpu-init bucket-name/key`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			bucket, key := sc.splitKeyValue(args[0], "/")
			return sc.errorHandler(sc.mpuCreate(ctx, bucket, key))
		},
	}
	rootCmd.AddCommand(mpuCreateCmd)

	mpuUploadCmd := &cobra.Command{
		Use:     "mpu-upload <bucket/key> <UploadId> <part-num:file>",
		Short:   "mpu-upload MPU part(s)",
		Aliases: []string{"mu"},
		Long: `upload a MPU Part usage:
* upload MPU part1
	s3cli mpu-upload bucket-name/key UploadId 1:localfile1
* upload MPU part2
	s3cli mpu-upload bucket-name/key UploadId 2:localfile2
* upload MPU part3 and part4
	s3cli mpu-upload bucket-name/key UploadId 3:localfile3 4:localfile4`,
		Args: cobra.MinimumNArgs(3),
		RunE: func(_ *cobra.Command, args []string) error {
			files := map[int64]string{}
			for _, v := range args[2:] {
				i, filename := sc.splitKeyValue(v, ":")
				if filename == "" {
					return sc.errorHandler(fmt.Errorf("unknown filename: %s", filename))
				}
				index, err := strconv.ParseInt(i, 10, 64)
				if err != nil {
					return sc.errorHandler(fmt.Errorf("invalid part-num: %v, error: %s", i, err))
				}
				files[index] = filename
			}

			bucket, key := sc.splitKeyValue(args[0], "/")
			return sc.errorHandler(sc.mpuUpload(ctx, bucket, key, args[1], files))
		},
	}
	rootCmd.AddCommand(mpuUploadCmd)

	mpuAbortCmd := &cobra.Command{
		Use:     "mpu-abort <bucket/key> <UploadId>",
		Short:   "abort a MPU request",
		Aliases: []string{"ma"},
		Long: `abort a mutiPartUpload request usage:
* abort a mpu request
	s3cli mpu-abort bucket-name/key UploadId`,
		Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			bucket, key := sc.splitKeyValue(args[0], "/")
			if bucket == "" {
				return sc.errorHandler(fmt.Errorf("unknown bucket <bucket/key>(%v)", args[0]))
			}
			if key == "" {
				return sc.errorHandler(fmt.Errorf("unknown key <bucket/key>(%v)", args[0]))
			}
			return sc.errorHandler(sc.mpuAbort(ctx, bucket, key, args[1]))
		},
	}
	rootCmd.AddCommand(mpuAbortCmd)

	mpuListCmd := &cobra.Command{
		Use:     "mpu-list <bucket/prefix>",
		Aliases: []string{"ml"},
		Short:   "list MPU",
		Long: `list multiPartUploads usage:
* list MPU
	s3cli mpu-list bucket-name/prefix`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			bucket, prefix := sc.splitKeyValue(args[0], "/")
			if bucket == "" {
				return sc.errorHandler(fmt.Errorf("unknown bucket <bucket/key>(%v)", args[0]))
			}
			return sc.errorHandler(sc.mpuList(ctx, bucket, prefix))
		},
	}
	rootCmd.AddCommand(mpuListCmd)

	mpuCompleteCmd := &cobra.Command{
		Use:     "mpu-complete <bucket/key> <UploadId> <part-etag> [<part-etag> ...]",
		Short:   "complete a MPU request",
		Aliases: []string{"mc"},
		Long: `complete a mutiPartUpload request usage:
* complete a MPU request
	s3cli mpu-complete bucket-name/key UploadId etag01 etag02 etag03`,
		Args: cobra.MinimumNArgs(3),
		RunE: func(_ *cobra.Command, args []string) error {
			bucket, key := sc.splitKeyValue(args[0], "/")
			if bucket == "" {
				return sc.errorHandler(fmt.Errorf("unknown bucket <bucket/key>(%v)", args[0]))
			}
			if key == "" {
				return sc.errorHandler(fmt.Errorf("unknown key <bucket/key>(%v)", args[0]))
			}
			etags := make([]string, len(args)-2)
			for i := range etags {
				etags[i] = args[i+2]
			}
			return sc.errorHandler(sc.mpuComplete(ctx, bucket, key, args[1], etags))
		},
	}
	rootCmd.AddCommand(mpuCompleteCmd)

	var mpuConcurrency = s3manager.DefaultUploadConcurrency
	mpuCmd := &cobra.Command{
		Use:   "mpu <bucket[/key]> [file]",
		Short: "mpu Object(mpu-create, mpu-upload and mpu-complete)",
		Long: `mpu Object usage:
* mpu a file
	s3cli mpu bucket /path/to/file
* mpu a file to Bucket/Key
	s3cli mpu bucket-name/key /path/to/file
`,
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			var fd *os.File
			bucket, key := sc.splitKeyValue(args[0], "/")
			var metadata map[string]*string
			for _, v := range objectMetadata {
				k, v := sc.splitKeyValue(v, ":")
				if k != "" && v != "" {
					if metadata == nil {
						metadata = make(map[string]*string)
					}
					metadata[k] = &v
				}
			}
			partSize, err := strconv.ParseInt(cmd.Flag("part-size").Value.String(), 10, 64)
			if err != nil {
				return fmt.Errorf("invalid part-size %s", cmd.Flag("part-size").Value.String())
			}

			fd, err = os.Open(args[1])
			if err != nil {
				return sc.errorHandler(err)
			}
			defer fd.Close()
			if objectContentType == "" {
				objectContentType = mime.TypeByExtension(filepath.Ext(args[1]))
			}
			if key == "" {
				key = filepath.Base(args[1])
			}

			err = sc.mpu(ctx, bucket, key, objectContentType, partSize<<20, mpuConcurrency, fd, metadata)

			return sc.errorHandler(err)
		},
	}
	mpuCmd.Flags().StringVar(&objectContentType, "content-type", "", "Object content-type(auto detect if not specified)")
	mpuCmd.Flags().Int64("part-size", s3manager.MinUploadPartSize>>20, "MPU part-size in MB")
	mpuCmd.Flags().IntVar(&mpuConcurrency, "concurrency", mpuConcurrency, "MPU concurrency num")
	mpuCmd.Flags().StringArrayVar(&objectMetadata, "md", nil, "Object user metadata(format Key:Value)")
	rootCmd.AddCommand(mpuCmd)

	//aws s3api --endpoint-url http://172.16.3.98:9020 --profile ak1 get-object-lock-configuration --bucket mybucket
}
