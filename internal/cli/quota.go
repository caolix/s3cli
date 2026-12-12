package cli

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/request"
	"github.com/aws/aws-sdk-go/service/s3"
	"github.com/spf13/cobra"
)

const (
	quotaSigningRegion = "us-east-1"
	quotaBucketPath    = "/{Bucket}?quota"
	quotaRootPath      = "/"
	quotaXMLType       = "application/xml"
	quotaFormType      = "application/x-www-form-urlencoded"
)

// bucketQuotaBody 是设置桶容量配额时提交的 XML。
type bucketQuotaBody struct {
	// XML 根元素。
	XMLName xml.Name `xml:"Quota"`
	// 原始的非负整数容量，零表示清除。
	Value string `xml:"StorageQuota"`
	// 容量单位，省略时由服务端使用 Byte。
	Unit string `xml:"StorageQuotaSize,omitempty"`
}

// addQuotaCommands 注册桶、账户和用户的配额设置及查询命令。
func addQuotaCommands(root *cobra.Command, sc *S3Cli) {
	for _, target := range []struct {
		name      string
		getAction string
		setAction string
	}{
		{name: "bucket"},
		{name: "account", getAction: "GetAccount", setAction: "UpdateAccountQuota"},
		{name: "user", getAction: "GetUser", setAction: "UpdateUserQuota"},
	} {
		root.AddCommand(&cobra.Command{
			Use:   fmt.Sprintf("get-%s-quota <%s>", target.name, target.name),
			Short: "Get MinPOS " + target.name + " quota",
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				return sc.sendQuotaRequest(cmd, args[0], target.getAction, nil)
			},
		})
		setName := "update-" + target.name + "-quota"
		if target.name == "bucket" {
			setName = "put-bucket-quota"
		}
		root.AddCommand(&cobra.Command{
			Use:     fmt.Sprintf("%s <%s> <value> [unit]", setName, target.name),
			Aliases: []string{"set-" + target.name + "-quota"},
			Short:   "Set MinPOS " + target.name + " quota (0 clears it)",
			Args:    cobra.RangeArgs(2, 3),
			RunE: func(cmd *cobra.Command, args []string) error {
				value, err := parseQuotaValue(args[1:])
				if err != nil {
					return err
				}
				return sc.sendQuotaRequest(cmd, args[0], target.setAction, &value)
			},
		})
	}
}

// parseQuotaValue 校验设置值，字节换算及换算后的上限由服务端校验。
func parseQuotaValue(args []string) (bucketQuotaBody, error) {
	value := bucketQuotaBody{Value: args[0]}
	if _, err := strconv.ParseUint(value.Value, 10, 63); err != nil {
		return value, fmt.Errorf("quota value must be a non-negative int64: %w", err)
	}
	if len(args) == 2 {
		value.Unit = args[1]
		switch value.Unit {
		case "Byte", "KB", "MB", "GB", "TB":
		default:
			return value, fmt.Errorf("unsupported quota unit %q; use Byte, KB, MB, GB, or TB", value.Unit)
		}
	}
	return value, nil
}

// sendQuotaRequest 使用现有 SDK 客户端构造并签名 MinPOS 配额请求。
func (sc *S3Cli) sendQuotaRequest(
	cmd *cobra.Command, target, action string, value *bucketQuotaBody,
) error {
	if sc.presign || v2Sign {
		return fmt.Errorf("quota commands require a signed V4 request; omit --presign and --v2sign")
	}

	operation := &request.Operation{
		Name: "MinPOSQuota", HTTPMethod: http.MethodGet, HTTPPath: quotaBucketPath,
	}
	var params interface{}
	var payload []byte
	var contentType string
	switch {
	case action != "":
		operation.HTTPMethod = http.MethodPost
		operation.HTTPPath = quotaRootPath
		form := url.Values{"Action": {action}, "Account": {target}}
		if value != nil {
			form.Set("CapacitySizeQuota", value.Value)
			if value.Unit != "" {
				form.Set("CapacityQuotaUnit", value.Unit)
			}
		}
		payload = []byte(form.Encode())
		contentType = quotaFormType
	case value != nil:
		operation.HTTPMethod = http.MethodPut
		params = &s3.HeadBucketInput{Bucket: aws.String(target)}
		var err error
		payload, err = xml.Marshal(value)
		if err != nil {
			return fmt.Errorf("encode bucket quota: %w", err)
		}
		contentType = quotaXMLType
	default:
		params = &s3.HeadBucketInput{Bucket: aws.String(target)}
	}

	req := sc.Client.NewRequest(operation, params, nil)
	req.SetContext(cmd.Context())
	req.ClientInfo.SigningRegion = quotaSigningRegion
	req.Handlers.Build.PushBack(func(r *request.Request) {
		if contentType != "" {
			r.HTTPRequest.Header.Set("Content-Type", contentType)
			r.SetBufferBody(payload)
		}
		sc.addCustomHeader(r.HTTPRequest)
	})

	var response []byte
	req.Handlers.Unmarshal.Clear()
	req.Handlers.Unmarshal.PushBack(func(r *request.Request) {
		defer r.HTTPResponse.Body.Close()
		response, r.Error = io.ReadAll(r.HTTPResponse.Body)
	})
	req.Handlers.UnmarshalError.Clear()
	req.Handlers.UnmarshalError.PushBack(readQuotaError)
	if err := req.Send(); err != nil {
		return err
	}
	if value == nil {
		_, err := fmt.Fprintln(cmd.OutOrStdout(), string(bytes.TrimRight(response, "\r\n")))
		return err
	}
	return nil
}

// readQuotaError 保留 MinPOS 返回的 HTTP 状态码、错误码和错误信息。
func readQuotaError(r *request.Request) {
	defer r.HTTPResponse.Body.Close()
	body, err := io.ReadAll(r.HTTPResponse.Body)
	if err != nil {
		r.Error = fmt.Errorf("HTTP %d: read quota error: %w", r.HTTPResponse.StatusCode, err)
		return
	}
	var response struct {
		// MinPOS 业务错误码。
		Code string
		// 服务端的错误描述。
		Message string
	}
	body = bytes.TrimSpace(body)
	if bytes.HasPrefix(body, []byte("{")) {
		err = json.Unmarshal(body, &response)
	} else {
		err = xml.Unmarshal(body, &response)
	}
	if err == nil && response.Code != "" {
		r.Error = fmt.Errorf("HTTP %d %s: %s", r.HTTPResponse.StatusCode, response.Code, response.Message)
		return
	}
	r.Error = fmt.Errorf("HTTP %d: %s", r.HTTPResponse.StatusCode, body)
}
