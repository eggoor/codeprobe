import sys

from commands import parse_command
from inventory import Inventory


def main():
    inv = Inventory()
    for line in sys.stdin:
        line = line.rstrip("\n").rstrip("\r")
        if line.strip() == "":
            continue
        try:
            cmd = parse_command(line)
        except ValueError:
            print("invalid input", file=sys.stderr)
            raise SystemExit(2)
        if cmd[0] == "add":
            inv.add(cmd[1], cmd[2])
        elif cmd[0] == "remove":
            result = inv.remove(cmd[1], cmd[2])
            if result is not None:
                print(result)
        elif cmd[0] == "reserve":
            result = inv.reserve(cmd[1], cmd[2], cmd[3])
            if result is not None:
                print(result)
        elif cmd[0] == "release":
            result = inv.release(cmd[1])
            if result is not None:
                print(result)
        elif cmd[0] == "commit":
            result = inv.commit(cmd[1])
            if result is not None:
                print(result)
        elif cmd[0] == "show":
            for sku, available, reserved in inv.show():
                print(f"{sku} {available} {reserved}")
        else:
            print("invalid input", file=sys.stderr)
            raise SystemExit(2)


if __name__ == "__main__":
    main()
