def parse_command(line):
    parts = line.split(" ")
    if len(parts) == 0:
        raise ValueError("empty")
    if parts[0] == "add" and len(parts) == 3:
        qty = _parse_qty(parts[2])
        return ("add", parts[1], qty)
    if parts[0] == "remove" and len(parts) == 3:
        qty = _parse_qty(parts[2])
        return ("remove", parts[1], qty)
    if parts[0] == "reserve" and len(parts) == 4:
        qty = _parse_qty(parts[3])
        return ("reserve", parts[1], parts[2], qty)
    if parts[0] == "release" and len(parts) == 2:
        return ("release", parts[1])
    if parts[0] == "commit" and len(parts) == 2:
        return ("commit", parts[1])
    if parts[0] == "show" and len(parts) == 1:
        return ("show",)
    raise ValueError("bad command")


def _parse_qty(value):
    if value == "" or not value.isdigit():
        raise ValueError("bad qty")
    qty = int(value)
    if qty <= 0:
        raise ValueError("bad qty")
    return qty
