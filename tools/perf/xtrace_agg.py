#!/usr/bin/env python3
"""Aggregate bash xtrace written with PS4='+ $EPOCHREALTIME file:line '."""
import collections, re, sys
ev = []
for l in open(sys.argv[1], errors='replace'):
    m = re.match(r'^\++ (\d+\.\d+) (\S*):(\d+) (.*)', l.rstrip('\n'))
    if m:
        ev.append((float(m.group(1)), m.group(2), int(m.group(3)), m.group(4)))
print('events', len(ev), 'span_ms %.0f' % ((ev[-1][0] - ev[0][0]) * 1000))
byfile, byline, count = collections.Counter(), collections.Counter(), collections.Counter()
for a, b in zip(ev, ev[1:]):
    d = b[0] - a[0]
    byfile[a[1]] += d
    byline[(a[1], a[2])] += d
    count[(a[1], a[2])] += 1
text = {(e[1], e[2]): e[3][:100] for e in ev}
print('-- by file (ms)')
for k, v in byfile.most_common(20):
    print('%8.1f %s' % (v * 1000, k))
print('-- by line (ms, count)')
for k, v in byline.most_common(int(sys.argv[2]) if len(sys.argv) > 2 else 40):
    print('%8.1f %5d %s:%d %s' % (v * 1000, count[k], k[0], k[1], text[k]))
