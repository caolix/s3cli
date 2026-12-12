package cli

import (
	"context"
	"fmt"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/spf13/cobra"
)

// addObjectCommands 注册对象访问、列表和预签名命令。
func addObjectCommands(ctx context.Context, rootCmd *cobra.Command, sc *S3Cli) {
	var objectMetadata []string
	var objectContentType, objectContentData string
	// presign(V2) command
	presignCmd := &cobra.Command{
		Use:   "presign <bucket/key>",
		Short: "presign(V2 and not escape URL path) a request",
		Long: `presign(V2 and not escape URL path) usage:
* presign a GET Object URL
	s3cli presign bucket-name/key(01)
* presign a DELETE Object URL
	s3cli presign -X delete bucket-name/key(01)
* presign a PUT Object URL and specify content-type
	s3cli presign -X PUT --content-type text/plain bucket-name/key(01)
	curl -X PUT -H content-type:text/plain -d test-str 'presign-url'`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			method := strings.ToUpper(cmd.Flag("method").Value.String())
			switch method {
			case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodPost, http.MethodDelete:
				break
			default:
				return sc.errorHandler(fmt.Errorf("invalid http method: %s", method))
			}
			var s string
			var err error
			s, err = sc.presignV2Raw(method, args[0], objectContentType)
			if err != nil {
				return sc.errorHandler(err)
			}
			fmt.Println(s)
			return nil
		},
	}
	presignCmd.Flags().StringP("method", "X", http.MethodGet, "http request method")
	presignCmd.Flags().StringVar(&objectContentType, "content-type", "", "http request content-type")
	rootCmd.AddCommand(presignCmd)

	// object upload(put)
	uploadObjectCmd := &cobra.Command{
		Use:     "upload <bucket[/key]> [file ...]",
		Aliases: []string{"put"},
		Short:   "upload Object(s)",
		Long: `upload Object(s) usage:
* upload a file
	s3cli upload bucket /path/to/file
* upload a file to Bucket/Key
	s3cli upload bucket-name/key /path/to/file
* upload files to Bucket
	s3cli upload bucket-name file1 file2 file3
	s3cli upload bucket-name *.txt
* upload files to Bucket with specified common prefix(dir/)
	s3cli upload bucket-name/dir/ file1 file2 file3
	s3cli upload bucket-name/dir2/ *.txt
* upload a Object with given contents
	s3cli upload bucket-name/key --data text-content
* presign(V4) a PUT Object URL
	s3cli upload bucket-name/key --presign`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) (err error) {
			var fd *os.File
			stream := cmd.Flag("stream").Changed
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
			if len(args) < 2 { // upload one Object
				if objectContentData != "" { // upload a Object with given content
					err = sc.putObject(ctx, bucket, key, objectContentType, metadata, stream, strings.NewReader(objectContentData))
				} else { // upload a zero-size Object
					err = sc.putObject(ctx, bucket, key, objectContentType, metadata, stream, fd)
				}
			} else if len(args) == 2 { // upload one file
				if key == "" {
					key = filepath.Base(args[1])
				}
				fd, err = os.Open(args[1])
				if err != nil {
					return sc.errorHandler(err)
				}
				defer fd.Close()
				if objectContentType == "" {
					objectContentType = mime.TypeByExtension(filepath.Ext(args[1]))
				}
				err = sc.putObject(ctx, bucket, key, objectContentType, metadata, stream, fd)
			} else { // upload files
				for _, v := range args[1:] {
					fd, err = os.Open(v)
					if err != nil {
						return sc.errorHandler(err)
					}
					if objectContentType == "" {
						objectContentType = mime.TypeByExtension(filepath.Ext(args[1]))
					}
					newKey := key + filepath.Base(v)
					err = sc.putObject(ctx, bucket, newKey, objectContentType, metadata, stream, fd)
					if err != nil {
						fd.Close()
						return sc.errorHandler(err)
					}
					fd.Close()
				}
			}
			return sc.errorHandler(err)
		},
	}
	uploadObjectCmd.Flags().StringVar(&objectContentType, "content-type", "", "Object content-type(auto detect if not specified)")
	uploadObjectCmd.Flags().StringVar(&objectContentData, "data", "", "Object content")
	uploadObjectCmd.Flags().BoolP("stream", "", false, "stream mode(header Transfer-Encoding: chunked)")
	uploadObjectCmd.Flags().StringArrayVar(&objectMetadata, "md", nil, "Object user metadata(format Key:Value)")
	rootCmd.AddCommand(uploadObjectCmd)

	headCmd := &cobra.Command{
		Use:   "head <bucket/key>",
		Short: "head Bucket or Object",
		Long: `head Bucket or Object usage:
* head a Bucket
	s3cli head bucket-name
* head a Object
	s3cli head bucket-name/key`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bucket, key := sc.splitKeyValue(args[0], "/")
			if key != "" {
				mt := cmd.Flag("mtime").Changed
				mts := cmd.Flag("mtimestamp").Changed
				return sc.errorHandler(sc.headObject(ctx, bucket, key, mt, mts))
			}
			return sc.errorHandler(sc.bucketHead(ctx, bucket))
		},
	}
	headCmd.Flags().BoolP("mtimestamp", "", false, "show Object mtimestamp")
	headCmd.Flags().BoolP("mtime", "", false, "show Object mtime")
	rootCmd.AddCommand(headCmd)

	aclCmd := &cobra.Command{
		Use:   "acl <bucket/key> [ACL]",
		Short: "get/set Bucket/Object ACL",
		Long: `get/set Bucket/Object ACL usage:
* get Bucket ACL
	s3cli acl bucket-name
* set Bucket ACL to public-read
	s3cli acl bucket-name public-read
* get Object ACL
	s3cli acl bucket-name/key
* set Object ACL to public-read
	s3cli acl bucket-name/key public-read

* all canned ACL(private,public-read,public-read-write,authenticated-read,aws-exec-read,bucket-owner-read,bucket-owner-full-control)
`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			bucket, key := sc.splitKeyValue(args[0], "/")
			if key != "" { // Object ACL
				if len(args) == 1 {
					return sc.errorHandler(sc.getObjectACL(ctx, bucket, key))
				}
				var acl string
				switch args[1] {
				case s3.ObjectCannedACLPrivate:
					acl = s3.ObjectCannedACLPrivate
				case s3.ObjectCannedACLPublicRead:
					acl = s3.ObjectCannedACLPublicRead
				case s3.ObjectCannedACLPublicReadWrite:
					acl = s3.ObjectCannedACLPublicReadWrite
				case s3.ObjectCannedACLAuthenticatedRead:
					acl = s3.ObjectCannedACLAuthenticatedRead
				case s3.ObjectCannedACLAwsExecRead:
					acl = s3.ObjectCannedACLAwsExecRead
				case s3.ObjectCannedACLBucketOwnerRead:
					acl = s3.ObjectCannedACLBucketOwnerRead
				case s3.ObjectCannedACLBucketOwnerFullControl:
					acl = s3.ObjectCannedACLBucketOwnerFullControl
				default:
					return sc.errorHandler(fmt.Errorf("invalid ACL: %s", args[1]))
				}
				return sc.errorHandler(sc.setObjectACL(ctx, bucket, key, acl))
			}
			// Bucket ACL
			if len(args) == 1 {
				return sc.errorHandler(sc.bucketACLGet(ctx, args[0]))
			}
			var acl string
			switch args[1] {
			case s3.BucketCannedACLPrivate:
				acl = s3.BucketCannedACLPrivate
			case s3.BucketCannedACLPublicRead:
				acl = s3.BucketCannedACLPublicRead
			case s3.BucketCannedACLPublicReadWrite:
				acl = s3.BucketCannedACLPublicReadWrite
			case s3.BucketCannedACLAuthenticatedRead:
				acl = s3.BucketCannedACLAuthenticatedRead
			default:
				return sc.errorHandler(fmt.Errorf("invalid ACL: %s", args[1]))
			}
			return sc.errorHandler(sc.bucketACLSet(ctx, args[0], acl))
		},
	}
	rootCmd.AddCommand(aclCmd)

	//aws --endpoint-url http://172.16.3.98:9020 --profile ak1 s3api list-buckets
	//aws --endpoint-url http://172.16.3.98:9020 --profile ak1 s3api list-objects --bucket mybucket
	var listMaxKeys int64
	listObjectCmd := &cobra.Command{
		Use:     "list [bucket[/prefix]]",
		Aliases: []string{"ls"},
		Short:   "list Buckets or Objects",
		Long: `list Buckets or Objects usage:
* list all my Buckets
	s3cli ls
* list Objects in a Bucket
	s3cli ls bucket-name
* list Objects with prefix(2019)
	s3cli ls bucket-name/2019
* list Objects(2006-01-02T15:04:05Z < modifyTime < 2020-06-03T00:00:00Z)
	s3cli ls bucket-name --start-time 2006-01-02T15:04:05Z --end-time 2020-06-03T00:00:00Z
* list Objects(2006-01-02T15:04:05Z < modifyTime < 2020-06-03T00:00:00Z) start with common prefix
	s3cli ls bucket-name/prefix --start-time 2006-01-02T15:04:05Z --end-time 2020-06-03T00:00:00Z
`,
		Args: cobra.RangeArgs(0, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			index := cmd.Flag("index").Changed
			delimiter := cmd.Flag("delimiter").Value.String()
			if len(args) == 1 { // list Objects
				stime, err := time.Parse("2006-01-02T15:04:05Z", cmd.Flag("start-time").Value.String())
				if err != nil {
					return sc.errorHandler(fmt.Errorf("invalid start-time %s, error %s", cmd.Flag("start-time").Value.String(), err))
				}
				etime, err := time.Parse("2006-01-02T15:04:05Z", cmd.Flag("end-time").Value.String())
				if err != nil {
					return sc.errorHandler(fmt.Errorf("invalid end-time %s, error %s", cmd.Flag("end-time").Value.String(), err))
				}

				bucket, prefix := sc.splitKeyValue(args[0], "/")
				if args[0] == bucket+"/" {
					bucket = args[0]
				}
				if cmd.Flag("all").Changed {
					return sc.errorHandler(sc.listAllObjects(ctx, bucket, prefix, delimiter, index, stime, etime))
				}
				marker := cmd.Flag("marker").Value.String()
				return sc.errorHandler(sc.listObjects(ctx, bucket, prefix, delimiter, marker, listMaxKeys, index, stime, etime))
			}

			// list all my Buckets
			return sc.errorHandler(sc.bucketList(ctx))
		},
	}
	listObjectCmd.Flags().StringP("marker", "m", "", "marker")
	listObjectCmd.Flags().Int64Var(&listMaxKeys, "maxkeys", 0, "max keys per list")
	listObjectCmd.Flags().StringP("delimiter", "d", "", "Object delimiter")
	listObjectCmd.Flags().BoolP("index", "i", false, "show Object index ")
	listObjectCmd.Flags().BoolP("all", "", false, "list all Objects")
	listObjectCmd.Flags().StringP("start-time", "", "2006-01-02T15:04:05Z", "show Objects modify-time after start-time(UTC)")
	listObjectCmd.Flags().StringP("end-time", "", "2060-01-02T15:04:05Z", "show Objects modify-time before end-time(UTC)")
	rootCmd.AddCommand(listObjectCmd)

	listObjectV2Cmd := &cobra.Command{
		Use:     "list-v2 [bucket[/prefix]]",
		Aliases: []string{"lsv2", "ls-v2"},
		Short:   "list Buckets or Objects(API V2)",
		Long: `list-v2 Buckets or Objects(API V2) usage:
* list all my Buckets
	s3cli list-v2
* list Objects in a Bucket
	s3cli list-v2 bucket-name
* list Objects with prefix(2019)
	s3cli list-v2 bucket-name/2019
* list Objects(2006-01-02T15:04:05Z < modifyTime < 2020-06-03T00:00:00Z)
	s3cli list-v2 bucket-name --start-time 2006-01-02T15:04:05Z --end-time 2020-06-03T00:00:00Z
* list Objects(2006-01-02T15:04:05Z < modifyTime < 2020-06-03T00:00:00Z) start with common prefix
	s3cli list-v2 bucket-name/prefix --start-time 2006-01-02T15:04:05Z --end-time 2020-06-03T00:00:00Z
`,
		Args: cobra.RangeArgs(0, 1),
		RunE: func(cmd *cobra.Command, args []string) error {
			index := cmd.Flag("index").Changed
			fetchOwner := cmd.Flag("owner").Changed
			delimiter := cmd.Flag("delimiter").Value.String()
			if len(args) == 1 { // list Objects
				stime, err := time.Parse("2006-01-02T15:04:05Z", cmd.Flag("start-time").Value.String())
				if err != nil {
					return sc.errorHandler(fmt.Errorf("invalid start-time %s, error %s", cmd.Flag("start-time").Value.String(), err))
				}
				etime, err := time.Parse("2006-01-02T15:04:05Z", cmd.Flag("end-time").Value.String())
				if err != nil {
					return sc.errorHandler(fmt.Errorf("invalid enf-time %s, error %s", cmd.Flag("end-time").Value.String(), err))
				}

				bucket, prefix := sc.splitKeyValue(args[0], "/")
				if args[0] == bucket+"/" {
					bucket = args[0]
				}
				if cmd.Flag("all").Changed {
					return sc.errorHandler(sc.listAllObjectsV2(ctx, bucket, prefix, delimiter, index, fetchOwner, stime, etime))
				}

				marker := cmd.Flag("marker").Value.String()
				return sc.errorHandler(sc.listObjectsV2(ctx, bucket, prefix, delimiter, marker, listMaxKeys, index, fetchOwner, stime, etime))
			}

			// list all my Buckets
			return sc.errorHandler(sc.bucketList(ctx))
		},
	}
	listObjectV2Cmd.Flags().StringP("marker", "m", "", "marker")
	listObjectV2Cmd.Flags().Int64Var(&listMaxKeys, "maxkeys", 0, "max keys")
	listObjectV2Cmd.Flags().StringP("delimiter", "d", "", "Object delimiter")
	listObjectV2Cmd.Flags().BoolP("index", "i", false, "show Object index")
	listObjectV2Cmd.Flags().BoolP("owner", "", false, "fetch owner")
	listObjectV2Cmd.Flags().BoolP("all", "", false, "list all Objects")
	listObjectV2Cmd.Flags().StringP("start-time", "", "2006-01-02T15:04:05Z", "show Objects modify-time after start-time(UTC)")
	listObjectV2Cmd.Flags().StringP("end-time", "", "2060-01-02T15:04:05Z", "show Objects modify-time before end-time(UTC)")
	rootCmd.AddCommand(listObjectV2Cmd)

	listVersionCmd := &cobra.Command{
		Use:     "list-version <bucket[/prefix]>",
		Aliases: []string{"lv"},
		Short:   "list Object versions",
		Long: `list Object versions usage:
* list Object Versions
	s3cli lv bucket-name
* list Object Versions with specified prefix
	s3cli lv bucket-name/prefix`,
		Args: cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			bucket, prefix := sc.splitKeyValue(args[0], "/")
			return sc.errorHandler(sc.listObjectVersions(ctx, bucket, prefix))
		},
	}
	rootCmd.AddCommand(listVersionCmd)

	deleteVersionCmd := &cobra.Command{
		Use:     "delete-version <bucket[/prefix]>",
		Aliases: []string{"dv"},
		Short:   "delete-version of Object",
		Long: `delete Object versions usage:
* delete a Object Version
	s3cli delete-version bucket-name/key --id version-id
* delete all Objects Versions with specified prefix
	s3cli delete-version bucket-name/prefix`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bucket, prefix := sc.splitKeyValue(args[0], "/")
			version := cmd.Flag("id").Value.String()
			return sc.errorHandler(sc.deleteObjectVersion(ctx, bucket, prefix, version))
		},
	}
	deleteVersionCmd.Flags().StringP("id", "", "", "Object versionID to delete")
	rootCmd.AddCommand(deleteVersionCmd)

	restoreObjectCmd := &cobra.Command{
		Use:     "restore <bucket/key> [versionID]",
		Aliases: []string{"restore"},
		Short:   "restore Object",
		Long: `restore Object usage:
* restore a Object
	s3cli restore bucket-name/key
* restore a Object version
	s3cli restore bucket-name/key versionID
`,
		Args: cobra.RangeArgs(1, 2),
		RunE: func(_ *cobra.Command, args []string) error {
			bucket, key := sc.splitKeyValue(args[0], "/")
			version := ""
			if len(args) > 1 {
				version = args[1]
			}
			err := sc.restoreObject(ctx, bucket, key, version)
			return sc.errorHandler(err)
		},
	}
	rootCmd.AddCommand(restoreObjectCmd)

	downloadObjectCmd := &cobra.Command{
		Use:     "download <bucket/key> [key...]",
		Aliases: []string{"get"},
		Short:   "download Object",
		Long: `download(get) Object usage:
* download a Object to ./
	s3cli download bucket-name/key
* download Objects to ./
	s3cli download bucket-name/key key2 key3
* presign(V4) a download Object URL
	s3cli download bucket-name/key --presign`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			bucket, key := sc.splitKeyValue(args[0], "/")
			objRange := cmd.Flag("range").Value.String()
			version := cmd.Flag("version").Value.String()
			err := sc.getObject(ctx, bucket, key, objRange, version)
			if err != nil {
				return sc.errorHandler(err)
			}
			if len(args) > 1 {
				for _, k := range args[1:] {
					err := sc.getObject(ctx, bucket, k, "", "")
					if err != nil {
						return sc.errorHandler(err)
					}
				}
			}
			return nil
		},
	}
	downloadObjectCmd.Flags().StringP("range", "r", "", "Object range to download, 0-64 means [0, 64]")
	downloadObjectCmd.Flags().StringP("version", "", "", "Object version to download")
	downloadObjectCmd.Flags().BoolP("overwrite", "w", false, "overwrite local file if exist")
	rootCmd.AddCommand(downloadObjectCmd)

	catObjectCmd := &cobra.Command{
		Use:   "cat <bucket/key>",
		Short: "cat Object",
		Long: `cat Object contents usage:
* cat a Object
	s3cli cat bucket-name/key`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			objRange := cmd.Flag("range").Value.String()
			version := cmd.Flag("version").Value.String()
			bucket, key := sc.splitKeyValue(args[0], "/")
			return sc.errorHandler(sc.catObject(ctx, bucket, key, objRange, version))
		},
	}
	catObjectCmd.Flags().StringP("range", "r", "", "Object range to cat, 0-64 means [0, 64]")
	catObjectCmd.Flags().StringP("version", "", "", "version to cat")
	rootCmd.AddCommand(catObjectCmd)

	renameObjectCmd := &cobra.Command{
		Use:     "rename <bucket/key> <bucket/key>",
		Aliases: []string{"ren", "mv"},
		Short:   "rename Object",
		Long: `rename Bucket/key to Bucket/key usage:
* specify destination key
	s3cli mv bucket-name/key1 bucket-name2/key2
* default destination key
	s3cli mv bucket-name/key1 bucket-name2`,
		Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
			bucket, key := sc.splitKeyValue(args[1], "/")
			if key == "" {
				_, key = sc.splitKeyValue(args[0], "/")
			}
			return sc.errorHandler(sc.renameObject(ctx, args[0], bucket, key))
		},
	}
	rootCmd.AddCommand(renameObjectCmd)

	var copyObjectReplaceMetadata bool
	copyObjectCmd := &cobra.Command{
		Use:     "copy <bucket/key> <bucket/key>",
		Aliases: []string{"cp"},
		Short:   "copy Object",
		Long: `copy Bucket/key to Bucket/key usage:
* specify destination Bucket and Key
	s3cli copy bucket-src/key-src bucket-dst/key-dst
* specify destination Bucket
	s3cli copy bucket-src/key-src bucket-dst/
* specify destination Key
	s3cli copy bucket-src/key-src key-dst`,
		Args: cobra.ExactArgs(2),
		RunE: func(_ *cobra.Command, args []string) error {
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
			srcBucket, srcKey := sc.splitKeyValue(args[0], "/")
			dstBucket := ""
			dstKey := ""
			if !strings.Contains(args[1], "/") {
				dstBucket = srcBucket
				dstKey = args[1]
			} else {
				dstBucket, dstKey = sc.splitKeyValue(args[1], "/")
				if dstKey == "" {
					dstKey = srcKey
				}
			}

			return sc.errorHandler(sc.copyObject(ctx, args[0], dstBucket, dstKey, objectContentType, metadata, copyObjectReplaceMetadata))
		},
	}
	copyObjectCmd.Flags().StringArrayVar(&objectMetadata, "md", nil, "new Object user metadata(format Key:Value)")
	copyObjectCmd.Flags().StringVar(&objectContentType, "content-type", "", "new Object Content-Type")
	copyObjectCmd.Flags().BoolVar(&copyObjectReplaceMetadata, "replace-md", false, "replace metadata(must be true if src and dst is the same file)")
	rootCmd.AddCommand(copyObjectCmd)

	deleteObjectCmd := &cobra.Command{
		Use:     "delete <bucket/key> [key...]",
		Aliases: []string{"rm"},
		Short:   "delete Bucket or Object(s)",
		Long: `delete Bucket or Object(s) usage:
* delete Bucket 
	s3cli delete bucket-name
* delete Bucket and all Objects
	s3cli delete bucket-name --force
* delete an Object
	s3cli delete bucket-name/key
* delete Objects
	s3cli delete bucket-name/key1 key2 key3 key4
* delete all Objects with same Prefix
	s3cli delete bucket-name/prefix --prefix`,
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			prefixMode := cmd.Flag("prefix").Changed
			force := cmd.Flag("force").Changed
			bucket, key := sc.splitKeyValue(args[0], "/")
			if len(args) > 1 {
				args[0] = key
				return sc.errorHandler(sc.deleteObjects(ctx, bucket, args))
			}
			if prefixMode {
				return sc.errorHandler(sc.deletePrefix(ctx, bucket, key))
			}
			if key == "" {
				return sc.errorHandler(sc.deleteBucketAndObjects(ctx, args[0], force))
			}

			return sc.errorHandler(sc.deleteObject(ctx, bucket, key))

		},
	}
	deleteObjectCmd.Flags().BoolP("force", "", false, "delete Bucket and all Objects")
	deleteObjectCmd.Flags().BoolP("prefix", "", false, "delete all Objects start with specified prefix")
	rootCmd.AddCommand(deleteObjectCmd)

}
