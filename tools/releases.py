#!/usr/bin/env python3
"""Publishes the changelog as GitHub releases: one per version, tagged vX.Y or vX.Y.Z.

Run by .github/workflows/releases.yml on every change of the changelog on main.
Missing releases are created, changed notes are rewritten, nothing is deleted.
--dry-run only shows what would be done. Needs the whole history and gh.
"""
import json, re, subprocess, sys, time

HEAD = re.compile(r'^## (?:Бета |Beta )?([0-9]+(?:\.[0-9]+){0,2})\s*$', re.M)


def run(*args, stdin=None):
    return subprocess.run(args, check=True, capture_output=True, text=True, input=stdin).stdout


def number(v):
    return v if '.' in v else '0.' + v  # "Бета 7" became 0.7


def order(v):
    return tuple(map(int, v.split('.')))


def sections(text):
    text = re.sub(r'<!--.*?-->', '', text, flags=re.S)  # holds a heading for old panels
    parts = HEAD.split(text)[1:]
    return {number(v): body.strip() for v, body in zip(parts[::2], parts[1::2])}


def commits(wanted):
    """The last commit of main that carried each version."""
    found = {}
    for sha in run('git', 'log', '--first-parent', '--reverse', '--format=%H', 'HEAD').split():
        files = subprocess.run(['git', 'show', sha + ':CHANGELOG.md'], capture_output=True, text=True).stdout
        text = re.sub(r'<!--.*?-->', '', files, flags=re.S)
        top = HEAD.search(text)
        if top and number(top[1]) in wanted:
            found[number(top[1])] = sha
    return found


def main():
    dry = '--dry-run' in sys.argv
    ru = sections(open('CHANGELOG.md', encoding='utf-8').read())
    en = sections(open('CHANGELOG.en.md', encoding='utf-8').read())
    versions = sorted(ru, key=order)
    at = commits(set(versions))
    have = {}
    if not dry:
        for r in json.loads(run('gh', 'api', '--paginate', '--slurp', 'repos/{owner}/{repo}/releases')):
            for x in r:
                have[x['tag_name']] = x
    for v in versions:
        tag, notes = 'v' + v, ru[v]
        if v in en:
            notes += '\n\n---\n\n**English**\n\n' + en[v]
        latest = '--latest=' + ('true' if v == versions[-1] else 'false')
        if tag in have:
            if (have[tag]['body'] or '').replace('\r\n', '\n').strip() != notes.strip() and not dry:
                run('gh', 'release', 'edit', tag, '--notes-file', '-', stdin=notes)
                print('updated', tag)
            continue
        # A version that never had a commit of its own goes to the next one.
        sha = next((at[w] for w in versions[versions.index(v):] if w in at), None)
        if sha is None:
            print('no commit for', tag)
            continue
        print('create', tag, sha[:7], '' if v in at else '(shares the next commit)')
        if not dry:
            run('gh', 'release', 'create', tag, '--target', sha, '--title', 'AirGate ' + v,
                latest, '--notes-file', '-', stdin=notes)
            time.sleep(2)  # GitHub limits how fast things may be created


if __name__ == '__main__':
    main()
