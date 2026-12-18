import sys


def main():
    text = sys.stdin.read()
    word = []
    counts = {}
    for ch in text:
        if ch.isascii() and (ch.isalnum() or ch == "'"):
            word.append(ch.lower())
        elif word:
            token = "".join(word)
            counts[token] = counts.get(token, 0) + 1
            word = []
    if word:
        token = "".join(word)
        counts[token] = counts.get(token, 0) + 1
    items = sorted(counts.items(), key=lambda item: (-item[1], item[0]))
    for token, count in items:
        print(f"{token} {count}")


if __name__ == "__main__":
    main()
