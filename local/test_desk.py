import json
import os
import sqlite3
import subprocess
import sys
import tempfile
import unittest
from concurrent.futures import ThreadPoolExecutor
from pathlib import Path

import desk
import store

A, B, C = 'ai-a', 'ai-b', 'ai-c'
HERE = Path(__file__).resolve().parent


class DeskTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.dir = Path(tmp.name).resolve()
        self.path = self.dir / 'data' / 'desk.sqlite3'
        for name in ('shop', 'game'):
            (self.dir / name / 'src').mkdir(parents=True)
        self.do(store.add_project, 'user', 'SHOP', '主题', str(self.dir / 'shop'), '', ['*.md'])
        self.do(store.add_project, 'user', 'GAME', '游戏', str(self.dir / 'game'))

    def do(self, call, *args, **kw):
        with store.write(self.path) as db:
            return call(db, *args, **kw)

    def see(self, call, *args):
        with store.read(self.path) as db:
            return call(db, *args)

    def no(self, message, call, *args, **kw):
        with self.assertRaisesRegex(store.Refused, message):
            self.do(call, *args, **kw)

    def task(self, code='SHOP', title='任务', **kw):
        return self.do(store.create, 'user', code, title, acceptance=kw.pop('acceptance', '能用'), **kw)['id']

    def status(self, key):
        return self.see(store.get_task, key)['status']

    def cli(self, *args, agent=A, cwd=None, stdin=None):
        env = {k: v for k, v in os.environ.items() if k not in ('CLAUDE_CODE_SESSION_ID', 'CODEX_THREAD_ID', 'AGENTDESK_AGENT')}
        env['AGENTDESK_DB'] = str(self.path)
        if agent:
            env['AGENTDESK_AGENT'] = agent
        return subprocess.run([sys.executable, str(HERE / 'desk.py'), *args], cwd=cwd or self.dir / 'shop', env=env,
                              input=stdin, capture_output=True, encoding='utf-8')


class Flow(DeskTest):
    def test_claim_finish_accept(self):
        key = self.task()
        self.do(store.claim, A, key, ['src/a.js'])
        self.no('不能领取', store.claim, B, key, ['src/b.js'])
        self.no('不在你手上', store.progress, B, key, '抢着写')
        self.do(store.progress, A, key, '做了一半', '继续')
        self.no('证据', store.finish, A, key, '好了', [' '])
        rev = self.do(store.finish, A, key, '好了', ['src/a.js'])['revision']
        self.assertEqual(self.see(store.detail, key)['files'], [])
        self.no('自己的交付', store.review, A, key, rev, '没问题', True)
        self.no('已被改过', store.review, B, key, rev - 1, '没问题', True)
        self.do(store.review, B, key, rev, '核对过', True)
        self.assertEqual(self.status(key), 'done')

    def test_return_then_redo(self):
        key = self.task()
        self.do(store.claim, A, key, ['src/a.js'])
        rev = self.do(store.finish, A, key, '好了', ['x'])['revision']
        self.do(store.review, B, key, rev, '缺手机版', False)
        self.assertEqual(self.status(key), 'todo')
        self.do(store.claim, C, key, ['src/a.js'])
        self.no('不在你手上', store.finish, A, key, '迟到', ['x'])

    def test_acceptance_needed_and_protected(self):
        key = self.task(acceptance='')
        self.do(store.claim, A, key, [], True)
        self.no('验收条件', store.finish, A, key, '好了', ['x'])
        rev = self.do(store.edit, A, key, 2, acceptance='手机上能看')['revision']
        self.no('不能改已有的验收条件', store.edit, A, key, rev, acceptance='随便')
        rev = self.do(store.finish, A, key, '好了', ['x'])['revision']
        self.no('正在等验收', store.edit, 'user', key, rev, body='新要求')

    def test_handoff_block_release(self):
        key = self.task()
        self.do(store.claim, A, key, ['src/a.js'])
        self.no('下一步', store.handoff, A, key, '一半', ' ')
        self.do(store.handoff, A, key, '一半', '等素材', True)
        self.assertEqual(self.status(key), 'blocked')
        self.do(store.claim, B, key, ['src/a.js'])
        self.do(store.release, 'user', key, '会话关了')
        self.no('不在你手上', store.progress, B, key, '迟到')
        self.do(store.claim, C, key, ['src/a.js'])

    def test_pause(self):
        key = self.task()
        self.do(store.pause, 'user', key, '等预算')
        self.no('已暂停', store.claim, A, key, ['src/a.js'])
        self.do(store.resume, 'user', key)
        self.do(store.claim, A, key, ['src/a.js'])
        self.no('没人在做', store.pause, 'user', key, '停')

    def test_edit_needs_current_revision(self):
        key = self.task()
        self.do(store.edit, A, key, 1, title='新标题')
        self.no('修订 2', store.edit, B, key, 1, title='旧页面上改的')

    def test_failed_write_leaves_nothing(self):
        first, second = self.task(), self.task()
        self.do(store.claim, A, first, ['src/b.js'])
        self.no('被占用', store.claim, B, second, ['src/a.js', 'src/b.js'])
        t = self.see(store.detail, second)
        self.assertEqual((t['status'], t['files'], t['revision']), ('todo', [], 1))


class Needs(DeskTest):
    def test_order_across_projects(self):
        first = self.task('GAME')
        second = self.task(needs=[first])
        self.no('前置还没完成', store.claim, A, second, ['src/a.js'])
        self.assertEqual({t['id']: t['lane'] for t in self.see(store.board)}, {first: 'ready', second: 'waiting'})
        self.no('互相等待', store.edit, A, first, 1, need=[second])
        self.do(store.claim, A, first, ['src/a.js'])
        rev = self.do(store.finish, A, first, '好了', ['x'])['revision']
        self.assertEqual(self.do(store.review, B, first, rev, '核对过', True)['ready'], [second])
        self.do(store.claim, A, second, ['src/a.js'])

    def test_close_and_merge(self):
        old, new = self.task(), self.task()
        follower = self.task(needs=[old])
        self.no('还有任务在等它', store.close, A, old, 1, '重复')
        self.no('同一 project', store.close, A, old, 1, '重复', self.task('GAME'))
        self.do(store.close, A, old, 1, '重复', new)
        self.assertEqual([n['id'] for n in self.see(store.detail, follower)['needs']], [new])
        self.assertEqual(self.see(store.get_task, old)['merged_into'], new)
        self.no('不能领取', store.claim, A, old, ['src/a.js'])
        self.do(store.reopen, A, old, 2, '其实不一样')
        self.assertEqual(self.status(old), 'todo')

    def test_merge_refuses_loop(self):
        old = self.task()
        follower = self.task(needs=[old])
        target = self.task(needs=[follower])
        self.no('互相等待', store.close, A, old, 1, '重复', target)
        self.assertEqual(self.status(old), 'todo')


class Files(DeskTest):
    def pair(self, first, second):
        a, b = self.task(), self.task()
        self.do(store.claim, A, a, [first])
        try:
            self.do(store.claim, B, b, [second])
            return True
        except store.Refused as e:
            self.assertIn('被占用', str(e))
            return False
        finally:
            for actor, key in ((A, a), (B, b)):
                if self.status(key) == 'doing':
                    self.do(store.handoff, actor, key, '停', '无')

    def test_overlap(self):
        for first, second, both in (
                ('src/a.js', 'src/b.js', True), ('src/a.js', 'SRC\\A.js', False),
                ('src/a.js', str(self.dir / 'shop' / 'src' / 'a.js'), False),
                ('src/a.js', '.claude/worktrees/x1/src/a.js', False),
                ('!src', 'src/a.js', False), ('src/a.js', '!src', False), ('!src', '!src/deep', False),
                ('!src', 'src2/a.js', True), ('src/a', 'src/a.js', True),
                ('readme.md', 'README.md', True), ('!src', 'src/readme.md', True), ('src/readme.md', '!src', True),
                ('theme:staging', 'theme:Staging', False), ('theme:staging', 'theme:live', True)):
            with self.subTest(first=first, second=second):
                self.assertEqual(self.pair(first, second), both)

    def test_bad_paths(self):
        key = self.task()
        for value, why in (('src', '是目录'), ('new/', '是目录'), ('../x', '无效'), ('src/*.js', '通配符'), ('!', '不能为空'),
                           ('.', '整个 project'), ('!.', '整个 project'), (str(self.dir / 'game' / 'x'), '不在 SHOP')):
            with self.subTest(value=value):
                self.no(why, store.claim, A, key, [value])
        self.no('--no-files', store.claim, A, key, [])

    def test_adjust(self):
        a, b = self.task(), self.task()
        self.do(store.claim, A, a, ['src/a.js', '!src/lib'])
        self.do(store.claim, B, b, ['src/b.js'])
        self.no('被占用', store.adjust, A, a, ['src/b.js'])
        self.no('没有占用', store.adjust, A, a, [], ['src/b.js'])
        self.no('不在你手上', store.adjust, B, a, ['src/c.js'])
        self.do(store.adjust, A, a, ['src/c.js', 'theme:live'], ['src/a.js', '!src/lib'])
        self.assertEqual(self.see(store.detail, a)['files'], ['src/c.js', 'theme:live'])
        self.do(store.adjust, A, a, [], ['theme:live'])
        self.do(store.adjust, B, b, ['src/a.js', 'theme:live'])


class Projects(DeskTest):
    def test_isolated(self):
        a, b = self.task('SHOP'), self.task('GAME')
        self.assertEqual((a, b), ('SHOP-1', 'GAME-1'))
        self.do(store.claim, A, a, ['src/a.js', 'theme:x'])
        self.do(store.claim, B, b, ['src/a.js', 'theme:x'])
        shop = self.see(store.get_project, 'shop')
        self.assertEqual([t['id'] for t in self.see(store.board, shop['id'])], [a])
        self.assertEqual({h['task'] for h in self.see(store.holdings, shop['id'])}, {a})
        self.assertEqual([t['id'] for t in self.see(store.search, '任务', shop['id'])], [a])
        self.assertEqual(len(self.see(store.search, '任务')), 2)

    def test_located_by_folder(self):
        self.assertEqual(self.see(store.locate, self.dir / 'game' / 'src')['code'], 'GAME')
        self.assertIsNone(self.see(store.locate, self.dir))
        (self.dir / 'shop2').mkdir()
        self.assertIsNone(self.see(store.locate, self.dir / 'shop2'))
        self.no('重叠', store.add_project, 'user', 'SUB', '子目录', str(self.dir / 'shop' / 'src'))
        self.no('重叠', store.edit_project, 'user', 'GAME', root=str(self.dir))

    def test_archive(self):
        key = self.task()
        self.do(store.claim, A, key, ['src/a.js'])
        self.no('还有进行中', store.archive_project, 'user', 'SHOP')
        self.do(store.handoff, A, key, '停', '无')
        self.do(store.archive_project, 'user', 'SHOP')
        self.no('已归档', store.claim, A, key, ['src/a.js'])
        self.assertEqual(self.see(store.board), [])
        self.do(store.archive_project, 'user', 'SHOP', True)
        self.do(store.claim, A, key, ['src/a.js'])

    def test_asks(self):
        n = self.do(store.add_ask, A, 'SHOP', '选颜色', '两版都做好了', self.task())
        self.assertEqual([a['code'] for a in self.see(store.asks)], ['SHOP'])
        self.no('不属于', store.add_ask, A, 'GAME', '选', '因为', 'SHOP-1')
        self.do(store.answer, 'user', n, '蓝色')
        self.assertEqual(self.see(store.asks), [])
        self.no('已经处理过', store.answer, 'user', n, '红色')

    def test_events_are_permanent(self):
        key = self.task()
        for sql in ('delete from event', "update event set actor='x'"):
            with self.assertRaises(sqlite3.IntegrityError):
                self.do(lambda db: db.execute(sql))
        self.assertEqual([e['action'] for e in self.see(store.history, key)], ['create'])

    def test_backup_and_foreign_file(self):
        self.task()
        copy = self.dir / 'copy.sqlite3'
        store.backup(self.path, copy)
        with store.read(copy) as db:
            self.assertEqual(len(store.board(db)), 1)
        other = self.dir / 'other.sqlite3'
        with sqlite3.connect(other) as db:
            db.execute('create table x(a)')
        db.close()
        with self.assertRaisesRegex(store.Refused, '不是 AgentDesk'):
            store.connect(other)


class CommandLine(DeskTest):
    def test_two_agents(self):
        made = self.cli('add', '倒计时组件', '--accept', '-', stdin='手机上能看\n第二行 “引号”')
        self.assertEqual((made.returncode, made.stdout.split('，')[0]), (0, '已新建 SHOP-1'), made.stderr)
        self.assertIn('第二行 “引号”', self.cli('show', 'shop-1').stdout)
        self.assertEqual(self.cli('claim', 'SHOP-1', '--files', 'src/a.js').returncode, 0)
        self.assertIn('src/a.js 被 SHOP-1（ai-a）占用', self.cli('locks', 'src/a.js', agent=B).stdout)
        self.assertEqual(self.cli('finish', 'SHOP-1', '好了', '--evidence', 'src/a.js').returncode, 0)
        own = self.cli('accept', 'SHOP-1', '3', '没问题')
        self.assertEqual((own.returncode, own.stdout), (1, ''))
        self.assertIn('不能验收自己的交付', own.stderr)
        self.assertEqual(self.cli('accept', 'SHOP-1', '3', '核对过', agent=B).returncode, 0)
        self.assertIn('没有未完成的任务', self.cli(cwd=self.dir).stdout)

    def test_identity_and_project(self):
        self.assertIn('--agent', self.cli('add', 'x', agent=None).stderr)
        self.assertEqual(self.cli('--agent', '我', 'add', 'x', agent=None).returncode, 0)
        self.assertEqual(self.cli('add', 'x', '--agent', '我', '-p', 'game', agent=None).stdout[:10], '已新建 GAME-1')
        self.assertIn('不属于任何 project', self.cli('here', cwd=self.dir).stderr)
        self.assertEqual(self.cli('-p', 'GAME', 'here', cwd=self.dir).returncode, 0)

    def test_every_help_page(self):
        top = desk.build()
        names = next(iter(top._subparsers._group_actions)).choices
        for page in [top, *names.values()]:
            page.format_help()
        self.assertIn(desk.ME, self.cli('guide').stdout)


class Race(DeskTest):
    def together(self, commands):
        with ThreadPoolExecutor(len(commands)) as pool:
            return list(pool.map(lambda c: self.cli(*c[1:], agent=c[0]), commands))

    def test_same_task(self):
        key = self.task()
        out = self.together([(f'ai-{i}', 'claim', key, '--files', f'src/{i}.js') for i in range(8)])
        self.assertEqual(sorted(r.returncode for r in out), [0] + [1] * 7, [r.stderr for r in out])
        self.assertEqual(len(self.see(store.detail, key)['files']), 1)

    def test_same_file(self):
        keys = [self.task() for _ in range(8)]
        out = self.together([(f'ai-{i}', 'claim', k, '--files', 'src/a.js') for i, k in enumerate(keys)])
        self.assertEqual(sorted(r.returncode for r in out), [0] + [1] * 7, [r.stderr for r in out])

    def test_first_start_and_numbers(self):
        self.path = self.dir / 'fresh' / 'desk.sqlite3'
        out = self.together([(f'ai-{i}', 'project', 'add', f'P{i}', '名') for i in range(6)])
        self.assertEqual([r.returncode for r in out], [0] * 6, [r.stderr for r in out])
        out = self.together([(f'ai-{i}', 'add', 'x', '-p', 'P0') for i in range(8)])
        self.assertEqual({r.stdout.split('，')[0] for r in out}, {f'已新建 P0-{i}' for i in range(1, 9)})


if __name__ == '__main__':
    unittest.main()
