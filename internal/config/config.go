package config

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

const (
	// DefaultPath 是当前工作目录中的默认配置文件。
	DefaultPath = "s3cli.conf"
	// PathFlag 是用于指定配置文件的全局选项。
	PathFlag = "config"
)

// s3ConfigFlags 将 rclone 的 S3 配置名称对应到现有命令行选项。
var s3ConfigFlags = map[string]string{
	"access_key_id":     "ak",
	"secret_access_key": "sk",
	"session_token":     "tk",
	"force_path_style":  "vhost-style",
	"v2_auth":           "v2sign",
}

// Load 从配置文件读取全局选项，并保留命令行显式指定的值。
func Load(root *cobra.Command, path string) error {
	flags := root.PersistentFlags()
	file, err := os.Open(path)
	if err != nil {
		if !flags.Changed(PathFlag) && errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("open config: %w", err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	seen := make(map[string]struct{})
	for line := 1; scanner.Scan(); line++ {
		text := strings.TrimSpace(scanner.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		key, value, ok := strings.Cut(text, "=")
		if !ok {
			return fmt.Errorf("%s:%d: expected key=value", path, line)
		}
		key = strings.TrimSpace(key)
		name := key
		if alias, exists := s3ConfigFlags[key]; exists {
			name = alias
		}
		flag := flags.Lookup(name)
		if flag == nil || key == PathFlag || flag.Value.Type() == "stringArray" {
			return fmt.Errorf("%s:%d: unsupported config option %q", path, line, key)
		}
		if _, duplicate := seen[name]; duplicate {
			return fmt.Errorf("%s:%d: duplicate config option %q", path, line, key)
		}
		seen[name] = struct{}{}
		if flag.Changed {
			continue
		}
		value = strings.TrimSpace(value)
		if key == "force_path_style" {
			pathStyle, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("%s:%d: invalid value for %q: %w", path, line, key, err)
			}
			value = strconv.FormatBool(!pathStyle)
		}
		if err := flag.Value.Set(value); err != nil {
			return fmt.Errorf("%s:%d: invalid value for %q: %w", path, line, key, err)
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("read config %q: %w", path, err)
	}
	return nil
}
