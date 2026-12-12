[![Go](https://github.com/shvc/s3cli/actions/workflows/go.yml/badge.svg)](https://github.com/shvc/s3cli/actions/workflows/go.yml)
## s3cli
s3cli is a command-line tool for AWS S3 compatible storage service.  
It is based on [aws-sdk-go](https://github.com/aws/aws-sdk-go)

## Build

Run `make` or `CGO_ENABLED=0 go build -o s3cli ./cmd/s3cli` from the repository root. The Makefile disables CGO for default builds, release packages, and the Docker binary.
Run the CLI from source with `go run ./cmd/s3cli --help`.

- `cmd/s3cli` contains the executable entry point.
- `internal/cli` contains the commands, S3 client, and request handling.
- `internal/config` contains the configuration file loader.

## Configuration

Commands read `s3cli.conf` from the current working directory when present.
To use a different file, run `s3cli --config /path/to/s3cli.conf ls`.
A missing default file is allowed. An unreadable or missing file explicitly
selected with `--config` causes an error.

Use one `key=value` entry per line. Blank lines and lines starting with `#`
are ignored. Values do not need quotes. The S3 options already supported by
s3cli follow the [rclone S3 configuration names](https://rclone.org/s3/).

| Configuration key | Command-line equivalent |
|---|---|
| `endpoint` | `--endpoint` |
| `region` | `--region` |
| `profile` | `--profile` |
| `access_key_id` | `--ak` |
| `secret_access_key` | `--sk` |
| `session_token` | `--tk` |
| `force_path_style` | `--vhost-style` with the opposite boolean value |
| `v2_auth` | `--v2sign` |

Other s3cli options use the long flag name without `--`. The file contains
a single configuration and does not use rclone remote sections.
Use command-line flags for repeated `--header` and `--query` options and for
options specific to a subcommand.

Explicit flags override file values. The existing environment and AWS SDK
fallbacks still apply when the corresponding settings are unset. Prefer an
AWS profile or environment variables for credentials. If you store keys in
a file, use a private file with restricted permissions.

## MinPOS capacity quota

The quota commands reuse the configured endpoint and credentials. They use S3
Signature V4 with signing region `us-east-1`.

```shell
s3cli put-bucket-quota demo-bucket 64 KB
s3cli get-bucket-quota demo-bucket

s3cli update-account-quota demo-account 1 GB
s3cli get-account-quota demo-account

s3cli update-user-quota demo-user 512 MB
s3cli get-user-quota demo-user

# Clear a quota
s3cli update-user-quota demo-user 0
```

Settings accept a non-negative integer and one of `Byte`, `KB`, `MB`, `GB`,
or `TB`. When the unit is omitted, the server uses `Byte`. The three updates
also accept `set-bucket-quota`, `set-account-quota`, and `set-user-quota` as
command aliases. Successful updates are silent. Queries print the server's
XML for buckets and JSON for accounts or users. A failed request exits with
a nonzero status and includes the service error code when available.

## Usage
#### Bucket operations  
```shell
# create bucket
s3cli -e http://192.168.55.2:9020 create-bucket bucket-name

# list(ls) all Buckets
s3cli ls

# bucket policy get/set
s3cli policy bucket-name                 # get
s3cli policy bucket-name '{policy-json}' # set

# bucket acl get/set
s3cli acl bucket-name             # get
s3cli acl bucket-name public-read # set

# bucket versioning get/set
s3cli version bucket-name

# bucket delete
s3cli delete bucket-name
```

#### Object operations  
- upload(put) Object(s)  
```shell
# upload file(s)
s3cli upload bucket-name/k0 --data KKKK          # upload a Object(k0) with content KKKK
s3cli upload bucket-name/k1 /etc/hosts           # upload a file and specify Key(k1)
s3cli upload bucket-name/k2 /etc/hosts --v2sign  # upload(V2 sign) a file and specify Key(k2)
s3cli upload bucket-name /etc/hosts              # upload a file and use filename(hosts) as Key
s3cli upload bucket-name *.txt                   # upload files and use filename as Key
s3cli upload bucket-name/dir/ *.txt              # upload files and set Prefix(dir/) to all uploaded Object
s3cli put bucket-name/k3 --presign               # presign(V4) a PUT Object URL
s3cli put bucket-name/k4 --presign --v2sign      # presign(V2) a PUT Object URL
```
- download(get) Object(s)  
```shell
# download Object(s)
s3cli download bucket-name/k1                    # download Object(k1) to current dir
s3cli download bucket-name/k2 --v2sign           # download(V2 sign) Object(k2) to current dir
s3cli download bucket-name/k1 k2 k3              # download Objects(k1, k2 and k3) to current dir
s3cli download bucket-name/k1 --presign          # presign(V4) a GET Object URL
s3cli download bucket-name/k2 --presign --v2sign # presign(V2) a GET Object URL
```

- list(ls) Objects  
```shell
# list Objects
s3cli list bucket-name           # list(default 1000 Objects)
s3cli list bucket-name --all     # list all Objects
s3cli list bucket-name/prefix    # list Objects with specified prefix
```

- delete(rm) Object(s)
```shell
# delete Object(s)
s3cli delete bucket-name/k0                    # delete an Object(k0)
s3cli delete bucket-name/k1 k2 k3              # delete Objects(k1,k2,k3)
s3cli delete bucket-name/dir/ --prefix         # delete all Objects with specified prefix(dir/)
s3cli delete bucket-name --force               # delete Bucket and all Objects
s3cli delete bucket-name/k4 --presign          # presign(V4) an DELETE Object URL
s3cli delete bucket-name/k4 --presign --v2sign # presign(V2) an DELETE Object URL
```

- presign(V2) URL with raw(not escape) URL path  
```shell
# presign URL and not escape key
s3cli presign 'bucket/key(0*1).txt'
http://192.168.55.2:9000/bucket/key(0*1).txt?AWSAccessKeyId=object_user1&Expires=1588503108&Signature=93gNcprC%2BQTvlvaBxr0EizIpehM%3D
```
