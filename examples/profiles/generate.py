#!/usr/bin/env python3
"""Generate the example task profiles in this folder.

Every gold answer is computed from the records below rather than typed by
hand, and every worked example uses a different record, so its answer differs
from the real one. Run from the repo root:

    python3 examples/profiles/generate.py

then import a file with Tasks -> New profile... -> Import tasks from a file.
"""
import datetime as dt
import json
import os

OUT = os.path.dirname(os.path.abspath(__file__))


def bundle(pid, name, description, system_prompt, categories, levels, tasks):
    return {
        "format": "llm-bench-tasks", "version": 1,
        "profile": {"id": pid, "name": name, "description": description, "system_prompt": system_prompt},
        "categories": [{"id": i, "label": l, "description": d} for i, l, d in categories],
        "levels": [{"level": n, "name": nm, "description": ds} for n, nm, ds in levels],
        "tasks": tasks,
    }


def task(tid, level, category, prompt, check, gold, ex_prompt, ex_answer):
    return {"id": tid, "level": level, "category": category, "prompt": prompt, "check": check,
            "gold": gold, "example": {"prompt": ex_prompt, "answer": ex_answer}}


def money(x):
    return f"{x:,.2f}"


# --------------------------------------------------------------------------- invoices

INVOICES = [
    dict(vendor="Northwind Traders", inv="NW-20418", client="Blue Harbor Cafe", currency="EUR", sym="€",
         date=dt.date(2026, 3, 2), terms=30, rate=19, contact="Maria Lopez",
         lines=[("Coffee beans 5kg", 4, 62.50), ("Paper cups (1000)", 3, 41.20), ("Oat milk 12x1L", 5, 18.90)],
         prev=310.00, paid=dt.date(2026, 2, 14)),
    dict(vendor="Greenfield Office Supply", inv="GOS-7731", client="Lumen Design Studio", currency="USD", sym="$",
         date=dt.date(2026, 4, 15), terms=14, rate=8, contact="Tom Becker",
         lines=[("Ergonomic chair", 2, 289.00), ("Desk lamp", 6, 34.50), ("A4 paper (box)", 10, 27.80)],
         prev=1250.00, paid=dt.date(2026, 3, 30)),
    dict(vendor="Kestrel Cloud Hosting", inv="KCH-2026-0912", client="Orbit Analytics", currency="GBP", sym="£",
         date=dt.date(2026, 9, 12), terms=21, rate=20, contact="Priya Shah",
         lines=[("VM hours (m5.large)", 720, 0.096), ("Block storage 500 GB", 1, 42.00), ("Support plan", 1, 120.00)],
         prev=88.40, paid=dt.date(2026, 8, 28)),
    dict(vendor="Atlas Freight Lines", inv="AFL-55102", client="Riverbend Foods", currency="USD", sym="$",
         date=dt.date(2026, 6, 30), terms=45, rate=0, contact="Jonas Weber",
         lines=[("Pallet transport Chicago-Denver", 12, 145.00), ("Liftgate service", 2, 75.00), ("Fuel surcharge", 1, 96.30)],
         prev=0.0, paid=dt.date(2026, 6, 1)),
    dict(vendor="Solaris Print Co", inv="SPC-0448", client="Maple Street Books", currency="EUR", sym="€",
         date=dt.date(2026, 11, 3), terms=10, rate=7, contact="Lea Martin",
         lines=[("Hardcover print run", 500, 3.85), ("Proof copies", 5, 12.00), ("Shipping to store", 1, 64.00)],
         prev=540.00, paid=dt.date(2026, 10, 20)),
    # examples only
    dict(vendor="Harbor Lights Electrical", inv="HLE-3307", client="Pine Ridge School", currency="USD", sym="$",
         date=dt.date(2026, 1, 20), terms=30, rate=6, contact="Sam Ortiz",
         lines=[("LED panel", 24, 39.90), ("Installation hours", 16, 55.00)],
         prev=200.00, paid=dt.date(2026, 1, 5)),
]


def amounts(r):
    subtotal = round(sum(q * p for _, q, p in r["lines"]), 2)
    tax = round(subtotal * r["rate"] / 100, 2)
    return subtotal, tax, round(subtotal + tax, 2)


def go_number(x):
    """How Go prints a float64 (shortest form): 1986.30 -> "1986.3"."""
    return f"{x:.2f}".rstrip("0").rstrip(".")


def long_date(d):
    return d.strftime("%B ") + str(d.day) + d.strftime(", %Y")


def email_text(r):
    _, _, total = amounts(r)
    due = r["date"] + dt.timedelta(days=r["terms"])
    return (f"Hi {r['client']} team,\n\nPlease find attached our invoice {r['inv']} dated {long_date(r['date'])}. "
            f"The amount due is {r['sym']}{money(total)} ({r['currency']}), payable by {long_date(due)}.\n\n"
            f"Kind regards,\n{r['contact']}\n{r['vendor']}")


def table_text(r, show_total=True, show_tax=True):
    subtotal, tax, total = amounts(r)
    rows = "\n".join(f"{n:<34}{q:>6}  {p:>9.3f}  {q * p:>10.2f}" for n, q, p in r["lines"])
    out = (f"{r['vendor'].upper()}\nINVOICE\nInvoice No: {r['inv']}        Date: {r['date'].strftime('%d/%m/%Y')}\n"
           f"Bill to: {r['client']}\n\n{'Item':<34}{'Qty':>6}  {'Unit':>9}  {'Amount':>10}\n{rows}\n\n"
           f"Subtotal: {money(subtotal)} {r['currency']}\n")
    if show_tax:
        out += f"VAT {r['rate']}%: {money(tax)} {r['currency']}\n"
    else:
        out += f"VAT rate: {r['rate']}%\n"
    if show_total:
        out += f"TOTAL DUE: {money(total)} {r['currency']}\n"
    out += f"Payment terms: net {r['terms']} days from the invoice date (dates are day/month/year)."
    return out


def reminder_text(r):
    _, _, total = amounts(r)
    due = r["date"] + dt.timedelta(days=r["terms"])
    return (f"From: accounts@{r['vendor'].split()[0].lower()}.example\nSubject: Fwd: payment reminder\n\n"
            f"> Our records show that invoice #{r['inv']} from {r['vendor']} is still open.\n"
            f"> Your previous balance of {money(r['prev'])} {r['currency']} was settled on {r['paid'].isoformat()}, thank you.\n"
            f"> The outstanding amount on this invoice is {money(total)} {r['currency']}, due {due.strftime('%d.%m.%Y')}.\n"
            f"> Please quote the invoice number with your payment.")


def invoice_tasks():
    recs, ex = INVOICES[:5], INVOICES[5]
    out = []
    asks = {
        "inv": "What is the invoice number? Reply with only the invoice number.",
        "vendor": "Which company issued this invoice? Reply with only the company name.",
        "total": "What is the total amount due? Reply with only the number.",
        "due": "On what date is payment due? Reply with only the date as YYYY-MM-DD.",
        "json": ('Extract the invoice as a JSON object with the keys "invoice_number" (string), "vendor" (string), '
                 '"total" (number) and "currency" (three-letter code). Reply with only the JSON.'),
        "schema": ('Extract the line items as a JSON object {"items": [{"name": string, "quantity": integer}]} '
                   'with one entry per invoice line. Reply with only the JSON.'),
        "tax": "How much VAT is charged on this invoice, in the invoice's currency? Reply with only the number.",
        "computed": ("The total line of this invoice is missing. Compute the total amount due, including VAT, "
                     "rounded to two decimals. Reply with only the number."),
        "net_due": "Payment is due net N days from the invoice date. On what date is payment due? Reply with only the date as YYYY-MM-DD.",
    }

    def q(text, ask):
        return f"{text}\n\n{ask}"

    # level 1: identifiers from a clear email or table
    for i, (r, fn) in enumerate([(recs[0], email_text), (recs[1], table_text), (recs[2], email_text)]):
        out.append(task(f"inv-l1-number-{i + 1}", 1, "ids", q(fn(r), asks["inv"]), {"type": "equals", "expected": r["inv"]},
                        r["inv"], q(fn(ex), asks["inv"]), ex["inv"]))
    for i, (r, fn) in enumerate([(recs[3], table_text), (recs[4], email_text)]):
        out.append(task(f"inv-l1-vendor-{i + 1}", 1, "ids", q(fn(r), asks["vendor"]),
                        {"type": "one_of", "one_of": [r["vendor"], r["vendor"] + " Ltd", r["vendor"] + " Inc"]},
                        r["vendor"], q(fn(ex), asks["vendor"]), ex["vendor"]))
    # level 2: amounts stated plainly
    for i, (r, fn) in enumerate([(recs[0], email_text), (recs[1], table_text), (recs[4], table_text)]):
        total = amounts(r)[2]
        out.append(task(f"inv-l2-total-{i + 1}", 2, "amounts", q(fn(r), asks["total"]),
                        {"type": "numeric", "expected": f"{total:.2f}", "tolerance": 0.005}, f"{total:.2f}",
                        q(fn(ex), asks["total"]), f"{amounts(ex)[2]:.2f}"))
    # level 3: dates in other formats, and amounts next to a distracting previous balance
    for i, r in enumerate([recs[0], recs[2], recs[3]]):
        due = r["date"] + dt.timedelta(days=r["terms"])
        fn = email_text if i != 1 else reminder_text
        exdue = ex["date"] + dt.timedelta(days=ex["terms"])
        out.append(task(f"inv-l3-due-{i + 1}", 3, "dates", q(fn(r), asks["due"]), {"type": "equals", "expected": due.isoformat()},
                        due.isoformat(), q(fn(ex), asks["due"]), exdue.isoformat()))
    for i, r in enumerate([recs[1], recs[4]]):
        total = amounts(r)[2]
        out.append(task(f"inv-l3-outstanding-{i + 1}", 3, "amounts", q(reminder_text(r), asks["total"]),
                        {"type": "numeric", "expected": f"{total:.2f}", "tolerance": 0.005}, f"{total:.2f}",
                        q(reminder_text(ex), asks["total"]), f"{amounts(ex)[2]:.2f}"))
    # level 4: structured output
    for i, r in enumerate([recs[0], recs[2], recs[3]]):
        total = amounts(r)[2]
        vals = {"invoice_number": r["inv"], "vendor": r["vendor"], "total": go_number(total), "currency": r["currency"]}
        gold = json.dumps({"invoice_number": r["inv"], "vendor": r["vendor"], "total": total, "currency": r["currency"]})
        exg = json.dumps({"invoice_number": ex["inv"], "vendor": ex["vendor"], "total": amounts(ex)[2], "currency": ex["currency"]})
        fn = table_text if i != 1 else email_text
        out.append(task(f"inv-l4-json-{i + 1}", 4, "json", q(fn(r), asks["json"]),
                        {"type": "json_keys", "keys": list(vals), "values": vals}, gold, q(fn(ex), asks["json"]), exg))
    for i, r in enumerate([recs[1], recs[4]]):
        names = [n for n, _, _ in r["lines"]]
        schema = {"type": "object", "required": ["items"], "additionalProperties": False, "properties": {
            "items": {"type": "array", "minItems": len(names), "maxItems": len(names), "items": {
                "type": "object", "required": ["name", "quantity"],
                "properties": {"name": {"type": "string"}, "quantity": {"type": "integer"}}}}}}
        gold = json.dumps({"items": [{"name": n, "quantity": qy} for n, qy, _ in r["lines"]]})
        exg = json.dumps({"items": [{"name": n, "quantity": qy} for n, qy, _ in ex["lines"]]})
        out.append(task(f"inv-l4-items-{i + 1}", 4, "json", q(table_text(r), asks["schema"]),
                        {"type": "json_schema", "schema": schema}, gold, q(table_text(ex), asks["schema"]), exg))
    # level 5: arithmetic the invoice doesn't spell out
    for i, r in enumerate([recs[0], recs[2]]):
        tax = amounts(r)[1]
        out.append(task(f"inv-l5-vat-{i + 1}", 5, "reasoning", q(table_text(r, show_tax=False), asks["tax"]),
                        {"type": "numeric", "expected": f"{tax:.2f}", "tolerance": 0.01}, f"{tax:.2f}",
                        q(table_text(ex, show_tax=False), asks["tax"]), f"{amounts(ex)[1]:.2f}"))
    for i, r in enumerate([recs[1], recs[4]]):
        total = amounts(r)[2]
        out.append(task(f"inv-l5-total-{i + 1}", 5, "reasoning", q(table_text(r, show_total=False), asks["computed"]),
                        {"type": "numeric", "expected": f"{total:.2f}", "tolerance": 0.01}, f"{total:.2f}",
                        q(table_text(ex, show_total=False), asks["computed"]), f"{amounts(ex)[2]:.2f}"))
    for i, r in enumerate([recs[3], recs[4]]):
        due = r["date"] + dt.timedelta(days=r["terms"])
        exdue = ex["date"] + dt.timedelta(days=ex["terms"])
        ask = asks["net_due"].replace("N", str(r["terms"]))
        exask = asks["net_due"].replace("N", str(ex["terms"]))
        out.append(task(f"inv-l5-netdue-{i + 1}", 5, "reasoning", q(table_text(r), ask), {"type": "equals", "expected": due.isoformat()},
                        due.isoformat(), q(table_text(ex), exask), exdue.isoformat()))
    return out


# --------------------------------------------------------------------------- support

LABELS = ["billing", "technical", "account", "shipping", "feature_request"]
TICKETS = [
    # (category, priority, language, order, sentiment, text)
    ("billing", "high", "English", "A-48213", "negative",
     "Hello, I was charged twice for order #A-48213 this morning, two identical payments of $86.40 on my card. Please refund the duplicate."),
    ("shipping", "medium", "English", "B-10577", "negative",
     "My order #B-10577 was supposed to arrive last Friday and the tracking page hasn't updated in six days. Where is my package?"),
    ("account", "high", "English", None, "negative",
     "I can't log in to my account. The password reset email never arrives and I've tried three times today."),
    ("technical", "medium", "English", None, "negative",
     "The mobile app crashes every time I open the 'My orders' screen. I'm on Android 15 and already reinstalled it. The website works fine."),
    ("feature_request", "low", "English", None, "positive",
     "Love the store! It would be great if you added a dark mode to the app and let me save several delivery addresses."),
    ("account", "urgent", "English", None, "negative",
     "Someone changed the email on my account and placed an order I didn't make. I think my account was hacked. Please lock it now."),
    ("billing", "low", "English", "C-22019", "neutral",
     "Could you send me a VAT invoice for order #C-22019? I need it for my company's expense report. The billing name should be Lumen Design Studio."),
    ("shipping", "medium", "English", "D-33840", "negative",
     "Order #D-33840 arrived but the box contained a blue kettle instead of the black one I ordered. How do I swap it?"),
    ("billing", "urgent", "English", None, "negative",
     "There are three charges on my credit card from your store that I never made, $49.99 each, all from last night. This looks like fraud."),
    ("technical", "low", "English", None, "neutral",
     "Small thing: on the checkout page the 'Apply coupon' button text is cut off on narrow screens. Coupons still work."),
    # other languages
    ("shipping", "medium", "Spanish", "E-55120", "negative",
     "Hola, mi pedido #E-55120 todavía no ha llegado y ya pasaron diez días. ¿Pueden decirme dónde está?"),
    ("billing", "high", "French", "F-71002", "negative",
     "Bonjour, j'ai été débité deux fois pour la commande #F-71002. Pouvez-vous rembourser le paiement en double ?"),
    ("account", "high", "German", None, "negative",
     "Hallo, ich kann mich seit gestern nicht mehr in mein Konto einloggen. Das Passwort wird immer als falsch angezeigt."),
    ("feature_request", "low", "Portuguese", None, "positive",
     "Olá! Adoro a vossa loja. Seria ótimo poder pagar com MB Way no checkout."),
    # mixed signals: the main problem decides
    ("billing", "high", "English", "G-90311", "negative",
     "The package for order #G-90311 arrived on time and everything is fine with it, but you charged my card $120 although the order total was $102. Please fix the amount."),
    ("shipping", "medium", "English", "H-12266", "neutral",
     "I'm happy with your prices and I already paid, but order #H-12266 shows 'label created' for five days now. Can you check with the courier?"),
    ("technical", "medium", "English", None, "negative",
     "Your prices are great and delivery is always fast, but since the last update the app freezes every time I add something to the cart, so I have to order on the website."),
]
# worked examples: a pool, so each task gets an example whose answer differs from the real one
EXAMPLE_TICKETS = [
    ("shipping", "medium", "English", "Z-00001", "negative",
     "My parcel for order #Z-00001 is stuck at the depot according to tracking. When will it be delivered?"),
    ("billing", "high", "English", "Z-00002", "negative",
     "I was charged $15 more than the price shown at checkout for order #Z-00002. Please refund the difference."),
    ("feature_request", "low", "English", None, "positive",
     "Great app! Please add an option to export my order history as a spreadsheet."),
    ("account", "urgent", "English", None, "negative",
     "I got an email saying my password was changed, but I didn't change it. Someone is in my account."),
    ("technical", "medium", "English", None, "neutral",
     "The price filter in search doesn't apply on the tablet app. It works on the website."),
]


def example_for(field, real):
    """The first example ticket whose answer for field differs from the real answer."""
    return next(e for e in EXAMPLE_TICKETS if e[field] != real)
PRIORITY_RULES = ("Priority rules: urgent = security problems (hacked account, card fraud, charges the customer never made); "
                  "high = money taken wrongly (double or wrong charge) or the customer cannot log in; "
                  "medium = a delivery or product problem, or a broken feature with a workaround; "
                  "low = questions, requests for documents or information, suggestions and cosmetic issues.")


def support_tasks():
    out = []
    lab = ", ".join(LABELS)
    ex = EXAMPLE_TICKETS[0]

    def t(text):
        return f"Ticket:\n\"\"\"\n{text}\n\"\"\"\n\n"

    ask_lang = "In which language is this ticket written? Reply with only the language name in English."
    ask_order = "What is the order number in this ticket? Reply with only the order number, without the # sign."
    ask_cat = f"Classify the main problem of this ticket into exactly one category: {lab}. Reply with only the category."
    ask_pri = f"{PRIORITY_RULES}\nWhat is the priority of this ticket? Reply with only one word: urgent, high, medium or low."
    ask_json = (f'{PRIORITY_RULES}\nTriage this ticket as a JSON object with the keys "category" (one of: {lab}), '
                '"priority" (urgent, high, medium or low) and "language" (language name in English). Reply with only the JSON.')
    ask_sent = "Is the customer's tone positive, negative or neutral? Reply with only one word."

    def lang_ex():
        return t("Bonjour, ma commande n'est pas encore arrivée."), "French"

    # level 1: language and order number
    for i, k in enumerate([10, 12, 13]):
        c, p, lg, o, s, text = TICKETS[k]
        ep, ea = lang_ex() if lg != "French" else (t("Hola, mi pedido no ha llegado."), "Spanish")
        out.append(task(f"sup-l1-lang-{i + 1}", 1, "language", t(text) + ask_lang, {"type": "equals", "expected": lg}, lg, ep + ask_lang, ea))
    for i, k in enumerate([0, 7, 10]):
        c, p, lg, o, s, text = TICKETS[k]
        out.append(task(f"sup-l1-order-{i + 1}", 1, "extract", t(text) + ask_order, {"type": "equals", "expected": o}, o,
                        t(ex[5]) + ask_order, ex[3]))
    # level 2: clear category and clear sentiment
    for i, k in enumerate([0, 1, 2, 3, 4]):
        c, p, lg, o, s, text = TICKETS[k]
        e = example_for(0, c)
        out.append(task(f"sup-l2-category-{i + 1}", 2, "classify", t(text) + ask_cat, {"type": "equals", "expected": c}, c,
                        t(e[5]) + ask_cat, e[0]))
    for i, k in enumerate([4, 5, 6]):
        c, p, lg, o, s, text = TICKETS[k]
        e = example_for(4, s)
        out.append(task(f"sup-l2-sentiment-{i + 1}", 2, "classify", t(text) + ask_sent, {"type": "equals", "expected": s}, s,
                        t(e[5]) + ask_sent, e[4]))
    # level 3: priority by explicit rules
    for i, k in enumerate([0, 5, 3, 9, 2, 8]):
        c, p, lg, o, s, text = TICKETS[k]
        e = example_for(1, p)
        out.append(task(f"sup-l3-priority-{i + 1}", 3, "priority", t(text) + ask_pri, {"type": "equals", "expected": p}, p,
                        t(e[5]) + ask_pri, e[1]))
    # level 4: full triage as JSON, including other languages
    for i, k in enumerate([1, 6, 11, 12]):
        c, p, lg, o, s, text = TICKETS[k]
        vals = {"category": c, "priority": p, "language": lg}
        e = example_for(0, c)
        out.append(task(f"sup-l4-triage-{i + 1}", 4, "json", t(text) + ask_json, {"type": "json_keys", "keys": list(vals), "values": vals},
                        json.dumps(vals), t(e[5]) + ask_json, json.dumps({"category": e[0], "priority": e[1], "language": e[2]})))
    # level 5: mixed signals, the main problem decides
    for i, k in enumerate([14, 15, 16]):
        c, p, lg, o, s, text = TICKETS[k]
        e = example_for(0, c)
        out.append(task(f"sup-l5-main-{i + 1}", 5, "classify", t(text) + ask_cat, {"type": "equals", "expected": c}, c,
                        t(e[5]) + ask_cat, e[0]))
    for i, k in enumerate([14, 13]):
        c, p, lg, o, s, text = TICKETS[k]
        vals = {"category": c, "priority": p, "language": lg}
        e = example_for(0, c)
        out.append(task(f"sup-l5-triage-{i + 1}", 5, "json", t(text) + ask_json, {"type": "json_keys", "keys": list(vals), "values": vals},
                        json.dumps(vals), t(e[5]) + ask_json, json.dumps({"category": e[0], "priority": e[1], "language": e[2]})))
    return out


# --------------------------------------------------------------------------- policy

POLICY = """ACME TRAVEL AND EXPENSE POLICY (version 3)
1. Meals: up to $50 per day for domestic travel and $75 per day for international travel. Alcohol is never reimbursed.
2. Hotels: up to $180 per night in standard cities and $260 per night in high-cost cities (New York, London, Tokyo, Zurich). Stays longer than 7 nights need written approval from a director.
3. Flights: economy class for flights under 6 hours; premium economy is allowed for flights of 6 hours or more. Business class always requires approval from a vice president (VP).
4. Ground transport: taxis and ride-shares are reimbursed. Car rentals are reimbursed only when a manager approved them before the trip. Driving a personal car is paid at $0.60 per mile.
5. Receipts: a receipt is required for every expense over $25. Expenses submitted more than 60 days after the trip ends are not reimbursed.
6. Travel days: the day of departure and the day of return count as half days, with half the daily meal limit."""

MEAL = {"domestic": 50, "international": 75}
HOTEL = {"standard": 180, "high-cost": 260}


def meal_total(kind, days):  # days >= 2: first and last are half days
    return MEAL[kind] * (days - 1)


def policy_tasks():
    out = []

    def q(question, reply):
        return f"{POLICY}\n\nQuestion: {question}\n{reply}"

    yn = "Answer with only yes or no."
    num = "Reply with only the number."

    def add(tid, level, cat, question, reply, check, gold, exq, exa):
        out.append(task(tid, level, cat, q(question, reply), check, gold, q(exq, reply), exa))

    # level 1: look up one rule
    add("pol-l1-hotel", 1, "lookup", "What is the maximum hotel rate per night in a high-cost city, in dollars?", num,
        {"type": "numeric", "expected": "260"}, "260", "What is the maximum hotel rate per night in a standard city, in dollars?", "180")
    add("pol-l1-mileage", 1, "lookup", "How much is paid per mile for driving a personal car, in dollars?", num,
        {"type": "numeric", "expected": "0.60", "tolerance": 0.001}, "0.60",
        "What is the daily meal limit for domestic travel, in dollars?", "50")
    add("pol-l1-alcohol", 1, "lookup", "Is alcohol ever reimbursed?", yn, {"type": "equals", "expected": "no"}, "no",
        "Are taxis reimbursed?", "yes")
    add("pol-l1-receipt", 1, "lookup", "Above what amount, in dollars, is a receipt required?", num,
        {"type": "numeric", "expected": "25"}, "25", "How many nights can a stay last before a director must approve it?", "7")
    # level 2: apply one rule
    cases = [
        ("pol-l2-meal", "Lena spent $68 on meals during one full day of a trip to Berlin (international travel). Is the full $68 within the meal limit?", 68 <= 75),
        ("pol-l2-hotel", "Omar booked a hotel in Chicago, a standard city, for $210 per night. Is that within the hotel limit?", 210 <= 180),
        ("pol-l2-receipt", "Ana took a $30 taxi and lost the receipt. Can the taxi be reimbursed?", False),
        ("pol-l2-late", "Ken's trip ended 75 days ago and he is submitting his expenses today. Will they be reimbursed?", 75 <= 60),
    ]
    exs = [("One full day of a domestic trip had $65 of meals. Is that within the meal limit?", "no"),
           ("A hotel in Tokyo costs $250 per night. Is that within the hotel limit?", "yes"),
           ("A $20 taxi has no receipt. Can it be reimbursed?", "yes"),
           ("Expenses are submitted 30 days after the trip ended. Will they be reimbursed?", "yes")]
    for (tid, question, ok), (exq, exa) in zip(cases, exs):
        ans = "yes" if ok else "no"
        add(tid, 2, "rules", question, yn, {"type": "equals", "expected": ans}, ans, exq, exa)
    # level 3: two rules at once
    cases = [
        ("pol-l3-flight", "Mia flies 7 hours to Singapore in premium economy without any special approval. Is that allowed?", True,
         "A 4-hour flight is booked in premium economy without approval. Is that allowed?", "no"),
        ("pol-l3-business", "Raj's manager approved a business-class seat for a 3-hour flight. Is that enough approval?", False,
         "A VP approved business class for a 10-hour flight. Is that enough approval?", "yes"),
        ("pol-l3-long-stay", "Sofia stays 9 nights in London at $240 per night with no written approval. Is the stay fully within policy?", False,
         "A stay of 5 nights in Zurich at $255 per night has no written approval. Is it within policy?", "yes"),
        ("pol-l3-rental", "Ben rented a car on his trip and his manager approved it the day after he returned. Is the rental reimbursed?", False,
         "A manager approved a car rental a week before the trip. Is the rental reimbursed?", "yes"),
    ]
    for tid, question, ok, exq, exa in cases:
        ans = "yes" if ok else "no"
        add(tid, 3, "rules", question, yn, {"type": "equals", "expected": ans}, ans, exq, exa)
    # level 4: compute an amount
    calcs = [
        ("pol-l4-meals-domestic", "A domestic trip leaves on Monday morning and returns on Wednesday evening. What is the most that can be reimbursed for meals in total, in dollars?",
         meal_total("domestic", 3), "A domestic trip lasts from Tuesday to Friday. What is the most that can be reimbursed for meals in total, in dollars?", meal_total("domestic", 4)),
        ("pol-l4-meals-intl", "An international trip lasts four calendar days, from departure on day 1 to return on day 4. What is the most that can be reimbursed for meals in total, in dollars?",
         meal_total("international", 4), "An international trip lasts two calendar days, departure and return. What is the most that can be reimbursed for meals in total, in dollars?", meal_total("international", 2)),
        ("pol-l4-mileage", "Eva drove her own car 120 miles for a client visit. How much is reimbursed for the driving, in dollars?",
         round(120 * 0.60, 2), "Someone drove a personal car 50 miles. How much is reimbursed, in dollars?", round(50 * 0.60, 2)),
    ]
    for tid, question, val, exq, exv in calcs:
        add(tid, 4, "calculation", question, num, {"type": "numeric", "expected": f"{val:g}", "tolerance": 0.01}, f"{val:g}", exq, f"{exv:g}")
    # level 5: several rules and arithmetic
    hotel = min(300, HOTEL["high-cost"]) * 2
    meals = min(80, 75) + min(70, 75)
    multi = [
        ("pol-l5-tokyo", "All receipts were kept and expenses were submitted 10 days after the trip. On an international trip to Tokyo, Noor paid $300 per night for 2 nights, and spent $80 and $70 on meals on two full days (not travel days). "
         "How much can be reimbursed for hotel and meals together, in dollars?", hotel + meals,
         "All receipts were kept. In New York someone paid $200 per night for 3 nights. How much can be reimbursed for the hotel, in dollars?", 3 * 200),
        ("pol-l5-mixed", "All receipts were kept and expenses were submitted on time. On a domestic trip from Monday to Wednesday (Monday departure, Wednesday return), Leo spent $60 on meals each day "
         "and stayed 2 nights in a standard city at $150 per night. How much is reimbursed for meals and hotel together, in dollars?",
         min(60, 25) + min(60, 50) + min(60, 25) + 2 * 150,
         "A domestic trip has one full day with $40 of meals and one standard-city night at $170. How much is reimbursed in total, in dollars?", 40 + 170),
        ("pol-l5-late", "Kim spent $500 on a hotel and $90 on meals on a trip that ended 90 days ago, with all receipts, and submits the expenses today. How much is reimbursed, in dollars?", 0,
         "Expenses of $120 with receipts are submitted 20 days after the trip, all within limits. How much is reimbursed, in dollars?", 120),
    ]
    for tid, question, val, exq, exv in multi:
        add(tid, 5, "calculation", question, num, {"type": "numeric", "expected": f"{val:g}", "tolerance": 0.01}, f"{val:g}", exq, f"{exv:g}")
    return out


def main():
    files = {
        "invoice-extraction.json": bundle(
            "invoices", "Invoice extraction",
            "Pull invoice numbers, vendors, amounts, dates and line items out of invoice emails, tables and payment reminders, as plain values or JSON.",
            "You extract data from business documents. Reply with exactly what is asked and nothing else.",
            [("ids", "Identifiers", "Invoice numbers and vendor names."),
             ("amounts", "Amounts", "Totals, including next to distracting numbers."),
             ("dates", "Dates", "Due dates in ISO format from other date formats."),
             ("json", "Structured output", "The invoice as JSON, checked by values or schema."),
             ("reasoning", "Calculation", "Amounts and dates the document doesn't state directly.")],
            [(1, "Read", "Copy an identifier."), (2, "Amounts", "Find the total."), (3, "Normalise", "Dates and distractors."),
             (4, "Structure", "JSON output."), (5, "Compute", "Arithmetic on the document.")],
            invoice_tasks()),
        "support-triage.json": bundle(
            "support", "Support ticket triage",
            "Classify customer support tickets for an online store: language, order number, category, sentiment and priority, alone or as a JSON triage record.",
            "You are a support triage assistant for an online store. Follow the instructions exactly and reply only with what is asked.",
            [("language", "Language", "Detect the ticket's language."),
             ("extract", "Extraction", "Pull the order number out of the ticket."),
             ("classify", "Classification", "Category and sentiment, including tickets with mixed signals."),
             ("priority", "Priority", "Apply written priority rules."),
             ("json", "Triage record", "Category, priority and language as JSON.")],
            [(1, "Read", "Language and order number."), (2, "Classify", "Clear-cut categories and tone."),
             (3, "Rules", "Priority by written rules."), (4, "Structure", "Full triage as JSON."), (5, "Judgement", "Mixed signals.")],
            support_tasks()),
        "policy-qa.json": bundle(
            "policy", "Travel policy Q&A",
            "Answer employees' questions about a travel and expense policy that is given in full: look up rules, apply them, combine them and compute reimbursable amounts.",
            "You answer questions about the company policy that is quoted in the message. Use only that policy. Reply with exactly what is asked.",
            [("lookup", "Look-up", "Find one value or rule."), ("rules", "Apply rules", "Decide yes or no from one or two rules."),
             ("calculation", "Calculation", "Compute reimbursable amounts.")],
            [(1, "Look up", "One value from the policy."), (2, "Apply", "One rule."), (3, "Combine", "Two rules at once."),
             (4, "Compute", "An amount from one rule."), (5, "Multi-step", "Several rules and arithmetic.")],
            policy_tasks()),
    }
    for name, b in files.items():
        with open(os.path.join(OUT, name), "w") as f:
            json.dump(b, f, indent=2, ensure_ascii=False)
            f.write("\n")
        print(f"{name}: {len(b['tasks'])} tasks")


if __name__ == "__main__":
    main()
