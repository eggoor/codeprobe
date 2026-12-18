class Inventory:
    def __init__(self):
        self._available = {}
        self._reserved = {}
        self._reservations = {}

    def add(self, sku, qty):
        self._available[sku] = self._available.get(sku, 0) + qty

    def remove(self, sku, qty):
        available = self._available.get(sku, 0)
        if qty > available:
            return f"insufficient {sku}"
        remaining = available - qty
        if remaining == 0:
            self._available.pop(sku, None)
        else:
            self._available[sku] = remaining
        return None

    def reserve(self, rid, sku, qty):
        if rid in self._reservations:
            return f"duplicate {rid}"
        available = self._available.get(sku, 0)
        if qty > available:
            return f"insufficient {sku}"
        remaining = available - qty
        if remaining == 0:
            self._available.pop(sku, None)
        else:
            self._available[sku] = remaining
        self._reserved[sku] = self._reserved.get(sku, 0) + qty
        self._reservations[rid] = (sku, qty)
        return None

    def release(self, rid):
        if rid not in self._reservations:
            return f"unknown {rid}"
        sku, qty = self._reservations.pop(rid)
        reserved = self._reserved.get(sku, 0) - qty
        if reserved == 0:
            self._reserved.pop(sku, None)
        else:
            self._reserved[sku] = reserved
        self._available[sku] = self._available.get(sku, 0) + qty
        return None

    def commit(self, rid):
        if rid not in self._reservations:
            return f"unknown {rid}"
        sku, qty = self._reservations.pop(rid)
        reserved = self._reserved.get(sku, 0) - qty
        if reserved == 0:
            self._reserved.pop(sku, None)
        else:
            self._reserved[sku] = reserved
        return None

    def show(self):
        skus = set(self._available.keys()) | set(self._reserved.keys())
        items = []
        for sku in sorted(skus):
            available = self._available.get(sku, 0)
            reserved = self._reserved.get(sku, 0)
            if available != 0 or reserved != 0:
                items.append((sku, available, reserved))
        return items
