package cmd

import (
	"github.com/spf13/cobra"
	"trojan/trojan"
)

// updateCmd 仅从二开仓库或显式指定的本地文件更新内核。
var updateCmd = &cobra.Command{
	Use:   "update",
	Short: "更新二开 trojan-go",
	Long:  "从 StevenYangCoder/trojan-go 安装指定或最新发行版，也可用 TROJAN_CORE_SOURCE 指定本地二开内核",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		version := ""
		if len(args) == 1 {
			version = args[0]
		}
		return trojan.InstallTrojan(version)
	},
}

func init() {
	rootCmd.AddCommand(updateCmd)
}
