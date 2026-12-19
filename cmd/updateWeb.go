package cmd

import (
	"fmt"
	"github.com/spf13/cobra"
)

// updateWebCmd 禁止通过上游脚本覆盖本二开管理端。
var updateWebCmd = &cobra.Command{
	Use:   "updateWeb",
	Short: "更新二开管理程序的说明",
	RunE: func(cmd *cobra.Command, args []string) error {
		return fmt.Errorf("请从 https://github.com/StevenYangCoder/trojan-web/releases 下载本二开制品并替换管理程序；禁止使用上游安装脚本")
	},
}

// init 注册管理程序更新命令。
func init() { rootCmd.AddCommand(updateWebCmd) }
