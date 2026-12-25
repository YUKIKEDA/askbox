"""Generate a disabled-by-default Teams notification definition using tenant bindings."""
import argparse
import json
import pathlib
import re
import zipfile

schema = json.loads((pathlib.Path(__file__).resolve().parents[1] /
                     'design/examples/notification.schema.json').read_text(encoding='utf-8'))
schema["properties"]["event_id"]["pattern"] = "^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$"


def connector(name, operation, parameters):
    return {"host": {"apiId": "/providers/Microsoft.PowerApps/apis/" + name,
                     "connectionName": name, "operationId": operation},
            "parameters": parameters, "authentication": "@parameters('$authentication')"}


def definition():
    drive = "shared_onedriveforbusiness"
    trigger = connector(drive, "OnNewFileV2", {"folderId": "FOLDER_ID",
                        "includeSubfolders": False, "inferContentType": False})
    post = connector("shared_teams", "PostMessageToConversation", {
        "poster": "Flow bot", "location": "Channel",
        "body/recipient/groupId": "TEAM_ID", "body/recipient/channelId": "CHANNEL_ID",
        "body/messageBody": '<p>Askbox　@{body(\'Event\')?[\'event\']}　<a href="ASKBOX_URL/#q/@{body(\'Event\')?[\'question_id\']}">質問 #@{body(\'Event\')?[\'question_id\']}</a></p>'})
    ack = connector(drive, "CreateFile", {"folderPath": "FOLDER_PATH",
        "name": "@concat(body('Event')?['event_id'], '.ack')",
        "body": "@body('Event')?['event_id']"})
    return {"$schema": "https://schema.management.azure.com/providers/Microsoft.Logic/schemas/2016-06-01/workflowdefinition.json#",
        "contentVersion": "1.0.0.0", "parameters": {"$authentication": {"type": "SecureObject", "defaultValue": {}},
            "$connections": {"type": "Object", "defaultValue": {}}},
        "triggers": {"Inbox": {"type": "OpenApiConnection", "inputs": trigger,
            "recurrence": {"frequency": "Minute", "interval": 3},
            "conditions": [{"expression": "@endsWith(toLower(coalesce(triggerOutputs()?['headers']?['x-ms-file-name'],'')),'.json')"}]}},
        "actions": {"Event": {"type": "ParseJson", "runAfter": {}, "inputs": {
            "content": "@json(base64ToString(triggerBody()?['$content']))", "schema": schema}},
            "Post": {"type": "OpenApiConnection", "inputs": post, "runAfter": {"Event": ["Succeeded"]}},
            "Receipt": {"type": "OpenApiConnection", "inputs": ack, "runAfter": {"Post": ["Succeeded"]}}}}


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--base", help="Trusted non-solution ZIP with OneDrive for Business and Teams connections")
    p.add_argument("--output", required=True)
    for k in ("folder_id", "folder_path", "team_id", "channel_id", "askbox_url"):
        p.add_argument("--" + k.replace("_", "-"), required=False)
    args = p.parse_args()
    data = json.dumps(definition(), ensure_ascii=False, indent=2)
    if not args.base:
        with open(args.output, "x", encoding="utf-8") as out:
            out.write(data + "\n")
        return
    if not re.fullmatch(r'https?://[a-zA-Z0-9.-]+(:[0-9]{1,5})?', args.askbox_url or ""):
        p.error("Expected Askbox origin without trailing slash")
    def bind(match):
        val = vars(args)[match.group().lower()]
        if not val or val.startswith('@') or '@{' in val:
            p.error("Missing or invalid " + match.group())
        return json.dumps(val, ensure_ascii=False)[1:-1]
    flow = json.loads(re.sub("FOLDER_ID|FOLDER_PATH|TEAM_ID|CHANNEL_ID|ASKBOX_URL", bind, data))
    with zipfile.ZipFile(args.base) as old:
        names = old.namelist()
        candidates = [n for n in names if n.endswith("/definition.json")]
        if len(candidates) != 1 or sum(f.file_size for f in old.infolist()) > 16000000:
            p.error("Expected a single small flow")
        name = candidates[0]
        obj = json.loads(old.read(name))
        props = obj["properties"]
        for key in ("shared_teams", "shared_onedriveforbusiness"):
            if key not in props["connectionReferences"]:
                p.error("Missing connection " + key)
        props["definition"] = flow
        props["displayName"] = "Askbox Teams"
        props["state"] = "Stopped"
        with zipfile.ZipFile(args.output, "x", compression=zipfile.ZIP_DEFLATED) as new:
            for n in names:
                new.writestr(n, json.dumps(obj, ensure_ascii=False).encode() if n == name else old.read(n))


if __name__ == "__main__":
    main()
