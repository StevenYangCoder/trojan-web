package core

import (
	"context"
	"fmt"
)

// RoutingUserByName 参数化查询路由所属用户，不读取或返回可显示密码。
func (mysql *Mysql) RoutingUserByName(ctx context.Context, name string) (*User, error) {
	db := mysql.GetDB()
	if db == nil {
		return nil, fmt.Errorf("无法连接用户数据库")
	}
	defer db.Close()
	user := new(User)
	err := db.QueryRowContext(ctx, "SELECT id, username, password FROM users WHERE BINARY username = ?", name).Scan(&user.ID, &user.Username, &user.EncryptPass)
	return user, err
}

// RoutingUsers 获取应用快照需要的当前用户身份，用于刷新密码变更和清理删除用户。
func (mysql *Mysql) RoutingUsers(ctx context.Context) ([]*User, error) {
	db := mysql.GetDB()
	if db == nil {
		return nil, fmt.Errorf("无法连接用户数据库")
	}
	defer db.Close()
	rows, err := db.QueryContext(ctx, "SELECT id, username, password FROM users")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	users := []*User{}
	for rows.Next() {
		user := new(User)
		if err := rows.Scan(&user.ID, &user.Username, &user.EncryptPass); err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}
