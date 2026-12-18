import sys


def fail():
    print("invalid input", file=sys.stderr)
    raise SystemExit(2)


def main():
    intervals = []
    for line in sys.stdin:
        line = line.rstrip("\n").rstrip("\r")
        if line.strip() == "":
            continue
        parts = line.split(" ")
        if len(parts) != 2:
            fail()
        try:
            start = int(parts[0])
            end = int(parts[1])
        except ValueError:
            fail()
        if start > end:
            fail()
        intervals.append((start, end))

    intervals.sort()

    merged = []
    for start, end in intervals:
        if not merged or start > merged[-1][1]:
            merged.append([start, end])
        elif end > merged[-1][1]:
            merged[-1][1] = end

    for start, end in merged:
        print(f"{start} {end}")


if __name__ == "__main__":
    main()
