import json
import sys

from greeting import reply

event = json.load(sys.stdin)
print(reply(event["text"]))
