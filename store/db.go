// Package store 是任务库的全部规则。
//
// 每个写入都在 Store.Write 的一个事务里运行。包内用 panic 传递拒绝和数据库错误，
// 在事务边界统一转成 error 并撤回，不会传到包外。
package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const version = 1

var schema = []string{
	`create table project(
        id integer primary key, code text not null unique, name text not null,
        root text not null default '', rules text not null default '', shared text not null default '[]',
        counter integer not null default 0, archived text)`,
	`create table task(
        id text primary key, project integer not null references project, number integer not null,
        title text not null, body text not null default '', acceptance text not null default '',
        status text not null default 'todo' check(status in ('todo','doing','review','blocked','done','closed')),
        paused text not null default '', priority integer not null default 2 check(priority between 0 and 3),
        holder text not null default '', author text not null, revision integer not null default 1,
        merged_into text references task, created text not null, touched text not null,
        check((status in ('doing','review')) = (holder != '')), unique(project, number))`,
	`create table need(task text not null references task, requires text not null references task, primary key(task, requires))`,
	`create table held(
        task text not null references task, project integer not null references project,
        path text not null, wide integer not null, primary key(task, path))`,
	`create table note(
        seq integer primary key, task text not null references task, kind text not null, actor text not null,
        at text not null, done text not null, next text not null, evidence text not null)`,
	`create table ask(
        id integer primary key, project integer not null references project, task text references task,
        title text not null, why text not null, actor text not null, at text not null, answer text, answered text)`,
	`create table event(
        seq integer primary key, project integer not null references project, task text references task,
        actor text not null, action text not null, detail text not null, at text not null)`,
	`create trigger event_no_update before update on event begin select raise(abort, '记录只增不改'); end`,
	`create trigger event_no_delete before delete on event begin select raise(abort, '记录只增不改'); end`,
	`create index task_status on task(project, status)`,
	`create index note_task on note(task)`,
	`create index event_task on event(task)`,
}

// Refused 是规则不允许，文字直接给调用者看。
type Refused string

func (r Refused) Error() string { return string(r) }

type failure struct{ err error }

func check(ok bool, format string, args ...any) {
	if !ok {
		panic(Refused(fmt.Sprintf(format, args...)))
	}
}

func must(err error) {
	if err != nil {
		panic(failure{err})
	}
}

type Store struct{ db *sql.DB }

// Tx 是一个进行中的事务，所有查看和修改都是它的方法。
type Tx struct{ tx *sql.Tx }

func Open(path string) (*Store, error) {
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, err
	}
	// 事务一开始就取得写入锁，检查和修改之间不会插进别的写入。
	dsn := "file:" + (&url.URL{Path: "/" + strings.TrimLeft(filepath.ToSlash(path), "/")}).EscapedPath() +
		"?_pragma=busy_timeout(15000)&_pragma=foreign_keys(1)&_txlock=immediate"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	s := &Store{db}
	err = s.Write(func(t *Tx) {
		found := one[int](t, "pragma user_version")
		if found == 0 {
			check(one[int](t, "select count(*) from sqlite_master") == 0, "%s 不是 AgentDesk 的任务库", path)
			for _, q := range schema {
				t.exec(q)
			}
			t.exec(fmt.Sprintf("pragma user_version=%d", version))
			return
		}
		check(found == version && one[int](t, "select count(*) from sqlite_master where name='held'") == 1,
			"%s 的版本是 %d，程序需要 %d", path, found, version)
	})
	if err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error { return s.db.Close() }

func (s *Store) Write(fn func(*Tx)) (err error) {
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() {
		switch p := recover().(type) {
		case nil:
			return
		case Refused:
			err = p
		case failure:
			err = p.err
		default:
			tx.Rollback()
			panic(p)
		}
		tx.Rollback()
	}()
	fn(&Tx{tx})
	return tx.Commit()
}

// Read 与 Write 用同一条连接，看到的总是完整的一次写入之后的状态。
func (s *Store) Read(fn func(*Tx)) error { return s.Write(fn) }

func (s *Store) Backup(dest string) error {
	if _, err := os.Stat(dest); !errors.Is(err, os.ErrNotExist) {
		return Refused(dest + " 已存在")
	}
	_, err := s.db.Exec("vacuum into ?", dest)
	return err
}

func (t *Tx) exec(q string, args ...any) int64 {
	r, err := t.tx.Exec(q, args...)
	must(err)
	n, err := r.RowsAffected()
	must(err)
	return n
}

// list 读完全部行再返回，因为一个事务里不能边读边写。
func list[T any](t *Tx, scan func(*sql.Rows, *T) error, q string, args ...any) []T {
	rows, err := t.tx.Query(q, args...)
	must(err)
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		var v T
		must(scan(rows, &v))
		out = append(out, v)
	}
	must(rows.Err())
	return out
}

func column[T any](t *Tx, q string, args ...any) []T {
	return list(t, func(r *sql.Rows, v *T) error { return r.Scan(v) }, q, args...)
}

func one[T any](t *Tx, q string, args ...any) T {
	var v T
	must(t.tx.QueryRow(q, args...).Scan(&v))
	return v
}

func (t *Tx) record(project int64, task any, actor, action string, detail map[string]any) {
	if detail == nil {
		detail = map[string]any{}
	}
	t.exec("insert into event(project,task,actor,action,detail,at) values(?,?,?,?,?,?)",
		project, task, actor, action, encode(detail), now())
}

func encode(v any) string {
	b, err := json.Marshal(v)
	must(err)
	return string(b)
}

func decode(s string) []string {
	out := []string{}
	must(json.Unmarshal([]byte(s), &out))
	return out
}

func now() string { return time.Now().UTC().Format("2006-01-02T15:04:05+00:00") }
