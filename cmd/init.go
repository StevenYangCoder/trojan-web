package cmd

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/spf13/cobra"
	"github.com/syndtr/goleveldb/leveldb"
	"trojan/core"
	"trojan/internal/trafficstats"
)

// initializeAdmin 仅在尚未初始化时保存管理员，禁止覆盖已有账号或密钥。
func initializeAdmin(password string, get func(string) (string, error), set func(string, string) error) error {
	existing, err := get("admin_pass")
	if err != nil && !errors.Is(err, leveldb.ErrNotFound) {
		return fmt.Errorf("读取管理员状态失败：%w", err)
	}
	if existing != "" {
		return nil
	}
	if len(password) < 12 || strings.ContainsAny(password, "\r\n") {
		return fmt.Errorf("首次管理员密码至少需要 12 个字节，且不能包含换行")
	}
	sum := sha256.Sum224([]byte(password))
	if err := set("admin_pass", fmt.Sprintf("%x", sum)); err != nil {
		return fmt.Errorf("保存管理员失败：%w", err)
	}
	return nil
}

// initializeServer 校验证书和数据库，按需创建用户表并初始化管理员。
func initializeServer(ctx context.Context, checkOnly, allowEmpty bool, password string) error {
	data, err := os.ReadFile(core.ServerConfigPath())
	if err != nil {
		return fmt.Errorf("读取服务器配置失败：%w", err)
	}
	var config core.ServerConfig
	if err = json.Unmarshal(data, &config); err != nil {
		return fmt.Errorf("服务器配置 JSON 无效：%w", err)
	}
	if config.RunType != "server" || !config.Mysql.Enabled || config.Mysql.Database == "" || config.Mysql.Username == "" || config.Mysql.ServerAddr == "" || config.Mysql.ServerPort < 1 || config.Mysql.ServerPort > 65535 || config.LocalPort < 1 || config.LocalPort > 65535 {
		return fmt.Errorf("需要有效的 server 配置、监听端口及已启用的 MySQL 数据库")
	}
	if _, err = tls.LoadX509KeyPair(config.SSl.Cert, config.SSl.Key); err != nil {
		return fmt.Errorf("TLS 证书或私钥无效：%w", err)
	}

	// 使用驱动生成 DSN，避免密码中特殊字符破坏连接格式，初始化不会建库或删表。
	connection := mysqlDriver.NewConfig()
	connection.User, connection.Passwd = config.Mysql.Username, config.Mysql.Password
	connection.Net = "tcp"
	connection.Addr = net.JoinHostPort(config.Mysql.ServerAddr, strconv.Itoa(config.Mysql.ServerPort))
	connection.DBName = config.Mysql.Database
	connection.Timeout = 5 * time.Second
	connection.ReadTimeout, connection.WriteTimeout = 5*time.Second, 5*time.Second
	db, err := sql.Open("mysql", connection.FormatDSN())
	if err != nil {
		return fmt.Errorf("打开数据库失败：%w", err)
	}
	defer db.Close()
	if err = db.PingContext(ctx); err != nil {
		return fmt.Errorf("连接现有 MySQL 数据库失败，请检查库名和账号权限：%w", err)
	}
	// 只读确认历史字段可查询；已有表不会执行建表、变更结构或更新用户记录。
	rows, schemaErr := db.QueryContext(ctx, core.UserSelectSQL+" LIMIT 0")
	if schemaErr == nil {
		if err := rows.Close(); err != nil {
			return fmt.Errorf("关闭用户表预检失败：%w", err)
		}
	} else {
		var mysqlErr *mysqlDriver.MySQLError
		missingTable := errors.As(schemaErr, &mysqlErr) && mysqlErr.Number == 1146
		if !missingTable {
			return fmt.Errorf("历史 users 表不兼容，未修改用户或表结构：%w", schemaErr)
		}
		if checkOnly {
			if allowEmpty {
				return nil
			}
			return fmt.Errorf("现有数据库缺少 users 表，已停止更新，未创建或修改用户数据")
		}
		if _, err = db.ExecContext(ctx, core.CreateTableSql); err != nil {
			return fmt.Errorf("首次创建 users 表失败：%w", err)
		}
	}
	if checkOnly {
		return nil
	}
	if err = (trafficstats.Store{DB: db}).Ensure(ctx); err != nil {
		return err
	}
	return initializeAdmin(password, core.GetValue, core.SetValue)
}

// newInitCommand 创建一键安装使用的可重复执行初始化命令。
func newInitCommand() *cobra.Command {
	var checkOnly, passwordStdin, allowEmpty bool
	command := &cobra.Command{
		Use: "init", Short: "校验现有数据库和证书，初始化用户表及管理员",
		Args: cobra.NoArgs,
		RunE: func(command *cobra.Command, args []string) error {
			password := ""
			if passwordStdin {
				raw, err := io.ReadAll(io.LimitReader(command.InOrStdin(), 4097))
				if err != nil {
					return fmt.Errorf("读取管理员密码失败：%w", err)
				}
				if len(raw) > 4096 {
					return fmt.Errorf("管理员密码过长")
				}
				password = strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r")
			}
			ctx, cancel := context.WithTimeout(command.Context(), 15*time.Second)
			defer cancel()
			if err := initializeServer(ctx, checkOnly, allowEmpty, password); err != nil {
				return err
			}
			fmt.Fprintln(command.OutOrStdout(), "服务器配置校验通过；已有账号、路由和管理员密码保持不变。")
			return nil
		},
	}
	command.Flags().BoolVar(&checkOnly, "check", false, "只校验证书和数据库连接，不写入表或管理员")
	command.Flags().BoolVar(&allowEmpty, "allow-empty-database", false, "仅首次安装预检允许数据库尚无 users 表")
	command.Flags().BoolVar(&passwordStdin, "admin-password-stdin", false, "从标准输入读取首次管理员密码")
	return command
}

// init 注册安装初始化命令。
func init() { rootCmd.AddCommand(newInitCommand()) }
