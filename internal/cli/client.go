package cli

import (
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/corehandlers"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/endpoints"
	"github.com/aws/aws-sdk-go/aws/request"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/s3"
)

const (
	defaultDialTimeout           = 10
	defaultResponseHeaderTimeout = 20
)

var (
	// endpoint ENV Var
	endpointEnvVar = "S3_ENDPOINT"
	// With virtualHostStyle=false:
	// 	https://s3.us-west-2.amazonaws.com/BUCKET/KEY
	// Without virtualHostStyle=true:
	// 	https://BUCKET.s3.us-west-2.amazonaws.com/KEY
	virtualHostStyle          = false
	dialTimeout               int
	responseHeaderTimeout     int
	retryNum                  int
	httpKeepAlive             = false
	v2Sign                    = false
	disableContentMd5Validate = false
	cleanURI                  = false
	noProxy                   = false
	insecureSkipVerify        = true // Skip TLS certificate verification (use with caution)
)

func newS3Client(sc *S3Cli) (*s3.S3, error) {
	if sc.endpoint == "" {
		sc.endpoint = os.Getenv(endpointEnvVar)
	}
	if sc.endpoint == "" {
		return nil, errors.New("unknown endpoint")
	}

	if !strings.HasPrefix(sc.endpoint, "http://") && !strings.HasPrefix(sc.endpoint, "https://") {
		sc.endpoint = "http://" + sc.endpoint
	}

	if sc.accessKey == "" {
		sc.accessKey = os.Getenv("AWS_ACCESS_KEY_ID")
		if sc.accessKey == "" {
			sc.accessKey = os.Getenv("AWS_ACCESS_KEY")
		}
	}

	if sc.secretKey == "" {
		sc.secretKey = os.Getenv("AWS_SECRET_ACCESS_KEY")
		if sc.secretKey == "" {
			sc.secretKey = os.Getenv("AWS_SECRET_KEY")
		}
	}

	if sc.accessKey == "" && sc.secretKey != "" {
		return nil, errors.New("unknown accessKey")
	}

	if sc.accessKey != "" && sc.secretKey == "" {
		return nil, errors.New("unknown secretKey")
	}

	if sc.tokenKey == "" {
		sc.tokenKey = os.Getenv("AWS_SESSION_TOKEN")
	}

	tp := &http.Transport{
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: insecureSkipVerify,
		},
		Dial:                  (&net.Dialer{Timeout: time.Duration(dialTimeout) * time.Second}).Dial,
		ResponseHeaderTimeout: time.Duration(responseHeaderTimeout) * time.Second,
		DisableKeepAlives:     !httpKeepAlive,
	}

	if !noProxy {
		tp.Proxy = http.ProxyFromEnvironment
	}

	sessionOptions := session.Options{
		SharedConfigState: session.SharedConfigEnable,
		Config: aws.Config{
			MaxRetries:                     aws.Int(retryNum),
			S3ForcePathStyle:               aws.Bool(!virtualHostStyle),
			S3DisableContentMD5Validation:  aws.Bool(disableContentMd5Validate),
			DisableRestProtocolURICleaning: aws.Bool(!cleanURI),
			HTTPClient: &http.Client{
				Transport: tp,
			},
			EndpointResolver: endpoints.ResolverFunc(
				func(service, region string, opts ...func(*endpoints.Options)) (endpoints.ResolvedEndpoint, error) {
					if service == "s3" {
						return endpoints.ResolvedEndpoint{
							URL:           sc.endpoint,
							SigningRegion: region,
							SigningName:   service,
							SigningMethod: "v4",
						}, nil
					}
					return endpoints.DefaultResolver().EndpointFor(service, region, opts...)
				}),
		},
	}
	if sc.region != "" {
		sessionOptions.Config.Region = aws.String(sc.region)
	}

	if sc.profile != "" {
		sessionOptions.Profile = sc.profile
	} else if sc.accessKey == "" && sc.secretKey == "" {
		sessionOptions.Config.Credentials = credentials.AnonymousCredentials
	} else {
		sessionOptions.Config.Credentials = credentials.NewStaticCredentials(sc.accessKey, sc.secretKey, sc.tokenKey)
	}
	ses := session.Must(session.NewSessionWithOptions(sessionOptions))

	if sc.debug > 0 {
		ses.Config.LogLevel = aws.LogLevel(aws.LogDebug + aws.LogLevelType(sc.debug-1))
	}
	svc := s3.New(ses)
	if v2Sign {
		cred, _ := sessionOptions.Config.Credentials.Get()
		svc.Handlers.Sign.Clear()
		// auto fill content-length header
		svc.Handlers.Sign.PushBackNamed(corehandlers.BuildContentLengthHandler)
		svc.Handlers.Sign.PushBack(func(req *request.Request) {
			if req.Config.Credentials == credentials.AnonymousCredentials {
				return
			}
			if req.ExpireTime > 0 {
				v2Presign(cred.AccessKeyID, cred.SecretAccessKey, req.ExpireTime, req.HTTPRequest, sc.debug)
			} else {
				sign(cred.AccessKeyID, cred.SecretAccessKey, req.HTTPRequest, sc.debug)
			}
		})
	}

	return svc, nil
}
