package main

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"

	_ "github.com/go-sql-driver/mysql"
	"github.com/jmoiron/sqlx"
)

var db *sqlx.DB

func initDB() (err error) {
	dsn := "root:123456@tcp(127.0.0.1:3306)/sql_demo?charset=utf8mb4&parseTime=True"
	// 也可以使用MustConnect连接不成功就panic ==open+ping(sql)
	db, err = sqlx.Connect("mysql", dsn)
	if err != nil {
		fmt.Printf("connect DB failed, err:%v\n", err)
		return
	}
	db.SetMaxOpenConns(20)
	db.SetMaxIdleConns(10)
	return
}

// sqlx 底层利用 Go 的 reflect 反射包：运行时读取结构体、
// 读取db:"xxx"标签，自动把查询出来的数据库字段值，赋值给结构体对应的字段，不用我们手动调用can()逐个接收。
// db表示在数据库中对应的字段名
type user struct {
	ID   int    `db:"id"`
	Age  int    `db:"age"`
	Name string `db:"name"`
}

// 拿到数据库一行一行的数据，根据标签匹配列名，通过反射把数据库的值写入结构体字段
// 要求：结构体字段首字母大写（公开，反射包才能访问到！小写的字段反射读不到，无法赋值）

// BatchInsertUsers 自行构造批量插入的语句
func BatchInsertUsers(users []*user) error {
	// 存放 (?, ?) 的slice
	valueStrings := make([]string, 0, len(users))
	// 存放values的slice
	valueArgs := make([]interface{}, 0, len(users)*2)
	// 遍历users准备相关数据
	for _, u := range users {
		// 此处占位符要与插入值的个数对应
		valueStrings = append(valueStrings, "(?, ?)")
		valueArgs = append(valueArgs, u.Name)
		valueArgs = append(valueArgs, u.Age)
	}
	// 自行拼接要执行的具体语句
	stmt := fmt.Sprintf("INSERT INTO user (name, age) VALUES %s",
		strings.Join(valueStrings, ","))
	//stmt=INSERT INTO user (name, age) VALUES (?,?),(?,?),(?,?)....
	_, err := db.Exec(stmt, valueArgs...)
	//`valueArgs...`：把参数展开，依次填充上面 SQL 里的 `?` 占位符
	return err
}

func (u user) Value() (driver.Value, error) {
	return []interface{}{u.Name, u.Age}, nil
}

// BatchInsertUsers2 使用sqlx.In帮我们拼接语句和参数，注意传入的参数是[]interface{}
func BatchInsertUsers2(users []interface{}) error {
	query, args, _ := sqlx.In(
		//(?)有几个数据写几个占位符,写3个，传3个参数
		"INSERT INTO user (name, age) VALUES (?), (?), (?)",
		users..., //表示展开切片users
	// 如果arg实现了driver.Valuer, sqlx.In 会通过调用 Value()来展开它
	)
	fmt.Println(query) // 查看生成的querystring，INSERT INTO user (name, age) VALUES (?, ?), (?, ?), (?, ?)
	fmt.Println(args)  // 查看生成的args，[xx 18 xxx 28 xxxx 38
	_, err := db.Exec(query, args...)
	return err
}

// BatchInsertUsers3 使用NamedExec实现批量插入
func BatchInsertUsers3(users []*user) error {
	_, err := db.NamedExec("INSERT INTO user (name, age) VALUES (:name, :age)", users)
	return err
}

// QueryByIDs 根据给定ID查询
func QueryByIDs(ids []int) (users []user, err error) {
	// 动态填充id
	//query 字符串，就是处理好的 SQL 语句
	//args 切片 `[]interface{}`，存要填充到占位符的数据
	query, args, err := sqlx.In("SELECT name, age FROM user WHERE id IN (?)", ids)
	if err != nil {
		return
	}
	//Rebind：把SQL里的占位符?，转换成当前数据库驱动支持的占位符格式，MySQL保持?
	query = db.Rebind(query)
	//db.Select：sqlx封装方法，执行SQL，自动把多行结果扫描进users切片
	err = db.Select(&users, query, args...)
	return
}

// QueryAndOrderByIDs 按照指定id查询并维护顺序
func QueryAndOrderByIDs(ids []int) (users []user, err error) {
	// 动态填充id
	strIDs := make([]string, 0, len(ids))
	for _, id := range ids {
		strIDs = append(strIDs, fmt.Sprintf("%d", id))
	}
	query, args, err := sqlx.In("SELECT name, age FROM user WHERE id IN (?) ORDER BY FIND_IN_SET(id, ?)", ids, strings.Join(strIDs, ","))
	if err != nil {
		return
	}
	//Rebind：把SQL里的占位符?，转换成当前数据库驱动支持的占位符格式，MySQL保持?
	query = db.Rebind(query)
	//db.Select：sqlx封装方法，执行SQL，自动把多行结果扫描进users切片
	err = db.Select(&users, query, args...)
	return
}

// 查询单条数据示例
func queryRowDemo() {
	sqlStr := "select id, name, age from user where id=?"
	var u user
	//&u用于修改变量值.
	err := db.Get(&u, sqlStr, 1)
	if err != nil {
		fmt.Printf("get failed, err:%v\n", err)
		return
	}
	fmt.Printf("id:%d name:%s age:%d\n", u.ID, u.Name, u.Age)
}

// 查询多条数据示例
func queryMultiRowDemo() {
	sqlStr := "select id, name, age from user where id > ?"
	var users []user
	err := db.Select(&users, sqlStr, 0)
	if err != nil {
		fmt.Printf("select failed, err:%v\n", err)
		return
	}
	for _, u := range users {
		fmt.Printf("id:%d name:%s age:%d\n", u.ID, u.Name, u.Age)
	}
}

// 插入数据
func insertRowDemo() {
	sqlStr := "insert into user(name, age) values (?,?)"
	ret, err := db.Exec(sqlStr, "沙河小王子", 19)
	if err != nil {
		fmt.Printf("insert failed, err:%v\n", err)
		return
	}
	theID, err := ret.LastInsertId() // 新插入数据的id
	if err != nil {
		fmt.Printf("get lastinsert ID failed, err:%v\n", err)
		return
	}
	fmt.Printf("insert success, the id is %d.\n", theID)
}

// 更新数据
func updateRowDemo() {
	sqlStr := "update user set age=? where id = ?"
	ret, err := db.Exec(sqlStr, 39, 6)
	if err != nil {
		fmt.Printf("update failed, err:%v\n", err)
		return
	}
	n, err := ret.RowsAffected() // 操作影响的行数
	if err != nil {
		fmt.Printf("get RowsAffected failed, err:%v\n", err)
		return
	}
	fmt.Printf("update success, affected rows:%d\n", n)
}

// 删除数据
func deleteRowDemo() {
	sqlStr := "delete from user where id = ?"
	ret, err := db.Exec(sqlStr, 6)
	if err != nil {
		fmt.Printf("delete failed, err:%v\n", err)
		return
	}
	n, err := ret.RowsAffected() // 操作影响的行数
	if err != nil {
		fmt.Printf("get RowsAffected failed, err:%v\n", err)
		return
	}
	fmt.Printf("delete success, affected rows:%d\n", n)
}

func insertUserDemo() (err error) {
	_, err = db.NamedExec(`INSERT INTO user (name,age) VALUES (:name,:age)`,
		map[string]interface{}{
			"name": "七米",
			"age":  28,
		})
	return
}
func namedQuery() {
	sqlStr := "SELECT * FROM user WHERE name=:name"
	// 使用map做命名查询
	rows, err := db.NamedQuery(sqlStr, map[string]interface{}{"name": "lisi"})
	if err != nil {
		fmt.Printf("name query failed, err:%v\n", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var u user
		//rows.StructScan(&u) 负责把数据库返回的一行数据扫描并赋值给 User 结构体 u。
		err := rows.StructScan(&u)
		if err != nil {
			fmt.Printf("scan failed, err:%v\n", err)
			continue
		}
		fmt.Printf("user:%#v\n", u)
	}
	u := user{Name: "王五"}
	// 使用结构体命名查询，根据结构体字段的 db tag进行映射
	rows, err = db.NamedQuery(sqlStr, u)
	if err != nil {
		fmt.Printf("name query failed, err:%v\n", err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var u user
		err := rows.StructScan(&u)
		if err != nil {
			fmt.Printf("scan failed, err:%v\n", err)
			continue
		}
		fmt.Printf("user:%#v\n", u)
	}
}
func transactionDemo2() (err error) {
	tx, err := db.Beginx() // 开启事务
	if err != nil {
		fmt.Printf("begin trans failed, err:%v\n", err)
		return err
	}
	defer func() {
		if p := recover(); p != nil {
			tx.Rollback()
			panic(p) // re-throw panic after Rollback
		} else if err != nil {
			fmt.Println("rollback")
			tx.Rollback() // err is non-nil; don't change it
		} else {
			err = tx.Commit() // err is nil; if Commit returns error update err
			fmt.Println("commit")
		}
	}()

	sqlStr1 := "Update user set age=20 where id=?"
	rs, err := tx.Exec(sqlStr1, 1)
	if err != nil {
		return err
	}
	n, err := rs.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("exec sqlStr1 failed")
	}

	sqlStr2 := "Update user set age=50 where id=?"
	rs, err = tx.Exec(sqlStr2, 5)
	if err != nil {
		return err
	}
	n, err = rs.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return errors.New("exec sqlStr1 failed")
	}
	return err
}

func main() {
	if err := initDB(); err != nil {
		fmt.Printf("init DB failed, err:%v\n", err)
		return
	}
	fmt.Println("init DB success...")
	//queryRowDemo()//id:1 name:qq age:18
	//queryMultiRowDemo()
	//id:1 name:qq age:18
	//id:3 name:王五 age:38
	//id:4 name:lisi age:28
	//id:5 name:小王子 age:18
	//id:6 name:沙河娜扎 age:18
	//insertRowDemo()
	//updateRowDemo()
	//deleteRowDemo()
	//insertUserDemo()
	//namedQuery()
	//user:main.user{ID:4, Age:28, Name:"lisi"}
	//user:main.user{ID:3, Age:38, Name:"王五"}
	//transactionDemo2()
	//u1 := user{Name: "xx", Age: 18}
	//u2 := user{Name: "xxx", Age: 28}
	//u3 := user{Name: "xxxx", Age: 38}
	//users := []interface{}{u1, u2, u3}
	//BatchInsertUsers2(users)
	//INSERT INTO user (name, age) VALUES (?, ?), (?, ?), (?, ?)
	//[xx 18 xxx 28 xxxx 38
	//users, err := QueryByIDs([]int{3, 5, 7, 8})
	//if err != nil {
	//	fmt.Printf("QueryByIDs failed, err:%v\n", err)
	//	return
	//}
	//for _, u := range users {
	//	fmt.Printf("user:%#v\n", u)
	//}
	//user:main.user{ID:0, Age:38, Name:"王五"}
	//user:main.user{ID:0, Age:50, Name:"小王子"}
	//user:main.user{ID:0, Age:19, Name:"沙河小王子"}
	//user:main.user{ID:0, Age:28, Name:"七米"}
	//1.用代码排序
	//2.让Mysql去排序
	//users, err := QueryAndOrderByIDs([]int{8, 7, 5, 3})
	//if err != nil {
	//	fmt.Printf("QueryAndOrderByIDs failed, err:%v\n", err)
	//	return
	//}
	//for _, u := range users {
	//	fmt.Printf("user:%#v\n", u)
	//}
	//user:main.user{ID:0, Age:28, Name:"七米"}
	//user:main.user{ID:0, Age:19, Name:"沙河小王子"}
	//user:main.user{ID:0, Age:50, Name:"小王子"}
	//user:main.user{ID:0, Age:38, Name:"王五"}
}
