import sys

if len(sys.argv) < 2:
    print("missing argument", file=sys.stderr)
    raise SystemExit(2)
print(sys.argv[1])
