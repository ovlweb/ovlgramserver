def reply(text):
    if text == "/start":
        return "Hello from Python. Send a sentence and I’ll count the words."
    return f"Word count: {len(text.split())}"
