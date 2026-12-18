namespace InventoryApp;

internal sealed class Inventory
{
    private readonly Dictionary<string, long> _available = new();
    private readonly Dictionary<string, long> _reserved = new();
    private readonly Dictionary<string, (string Sku, long Qty)> _reservations = new();

    public void Add(string sku, long qty)
    {
        _available.TryGetValue(sku, out long current);
        _available[sku] = current + qty;
    }

    public string? Remove(string sku, long qty)
    {
        _available.TryGetValue(sku, out long available);
        if (qty > available)
        {
            return $"insufficient {sku}";
        }

        long remaining = available - qty;
        if (remaining == 0)
        {
            _available.Remove(sku);
        }
        else
        {
            _available[sku] = remaining;
        }

        return null;
    }

    public string? Reserve(string id, string sku, long qty)
    {
        if (_reservations.ContainsKey(id))
        {
            return $"duplicate {id}";
        }

        _available.TryGetValue(sku, out long available);
        if (qty > available)
        {
            return $"insufficient {sku}";
        }

        long remaining = available - qty;
        if (remaining == 0)
        {
            _available.Remove(sku);
        }
        else
        {
            _available[sku] = remaining;
        }

        _reserved.TryGetValue(sku, out long reserved);
        _reserved[sku] = reserved + qty;
        _reservations[id] = (sku, qty);
        return null;
    }

    public string? Release(string id)
    {
        if (!_reservations.TryGetValue(id, out var reservation))
        {
            return $"unknown {id}";
        }

        _reservations.Remove(id);
        _reserved.TryGetValue(reservation.Sku, out long reserved);
        long remainingReserved = reserved - reservation.Qty;
        if (remainingReserved == 0)
        {
            _reserved.Remove(reservation.Sku);
        }
        else
        {
            _reserved[reservation.Sku] = remainingReserved;
        }

        _available.TryGetValue(reservation.Sku, out long available);
        _available[reservation.Sku] = available + reservation.Qty;
        return null;
    }

    public string? Commit(string id)
    {
        if (!_reservations.TryGetValue(id, out var reservation))
        {
            return $"unknown {id}";
        }

        _reservations.Remove(id);
        _reserved.TryGetValue(reservation.Sku, out long reserved);
        long remainingReserved = reserved - reservation.Qty;
        if (remainingReserved == 0)
        {
            _reserved.Remove(reservation.Sku);
        }
        else
        {
            _reserved[reservation.Sku] = remainingReserved;
        }

        return null;
    }

    public List<(string Sku, long Available, long Reserved)> Show()
    {
        var skus = new SortedSet<string>(StringComparer.Ordinal);
        foreach (string sku in _available.Keys)
        {
            skus.Add(sku);
        }
        foreach (string sku in _reserved.Keys)
        {
            skus.Add(sku);
        }

        var items = new List<(string Sku, long Available, long Reserved)>();
        foreach (string sku in skus)
        {
            _available.TryGetValue(sku, out long available);
            _reserved.TryGetValue(sku, out long reserved);
            if (available != 0 || reserved != 0)
            {
                items.Add((sku, available, reserved));
            }
        }

        return items;
    }
}
