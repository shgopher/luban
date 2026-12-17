import json, random
random.seed(4556)
cats = ["books", "games", "home", "food", "clothes", "toys", "sports", "beauty"]
status = ["paid", "refund", "pending"]
tenants = [f"t{i:02d}" for i in range(20)]
skus = [f"sku-{i:03d}" for i in range(30)]
with open("orders.ndjson", "w") as f:
    for i in range(30000):
        day = random.randint(0, 29)
        doc = {
            "order_id": f"o{i}",
            "tenant": random.choice(tenants),
            "category": cats[i % len(cats)],
            "status": random.choice(status),
            "amount": round(random.uniform(1, 1000), 2),
            "created_at": f"2026-11-{day+1:02d}T10:00:00Z",
            "user_id": f"u{random.randrange(5000):04d}",
            "note": f"order for {cats[i % len(cats)]} item number {i}",
            "items": [
                {"sku": random.choice(skus), "qty": random.randint(1, 3), "price": round(random.uniform(1, 100), 2)}
                for _ in range(random.randint(1, 2))
            ],
        }
        f.write(json.dumps({"index": {"_index": "orders", "_id": doc["order_id"]}}) + "\n")
        f.write(json.dumps(doc, ensure_ascii=False) + "\n")
