"""Exercise packaging with fictional connections and no network."""
import json
import pathlib
import subprocess
import sys
import tempfile
import zipfile

here = pathlib.Path(__file__).resolve().parent
generator = here / "teams-flow.py"
with tempfile.TemporaryDirectory() as directory:
    root = pathlib.Path(directory)
    template = root / "template.json"
    subprocess.run([sys.executable, generator, "--output", template], check=True)
    assert json.loads(template.read_text(encoding="utf-8")) == json.loads(
        (here.parent / "design/examples/teams-flow.json").read_text(encoding="utf-8"))
    base = root / "base.zip"
    name = "Microsoft.Flow/flows/demo/definition.json"
    refs = {"shared_teams": {}, "shared_onedriveforbusiness": {}}
    with zipfile.ZipFile(base, "x") as z:
        z.writestr(name, json.dumps({"properties": {"connectionReferences": refs}}))
    output = root / "new.zip"
    subprocess.run([sys.executable, generator, "--base", base, "--output", output,
                    "--folder-id", "demo", "--folder-path", "/Askbox", "--team-id", "a",
                    "--channel-id", "b", "--askbox-url", "https://demo.invalid"], check=True)
    with zipfile.ZipFile(output) as z:
        props = json.loads(z.read(name))["properties"]
    assert props["state"] == "Stopped" and props["connectionReferences"] == refs
    steps = props["definition"]["actions"]
    assert steps["Receipt"]["runAfter"] == {"Post": ["Succeeded"]}
    assert steps["Post"]["runAfter"] == {"Event": ["Succeeded"]}
    assert "https://demo.invalid/#q/" in steps["Post"]["inputs"]["parameters"]["body/messageBody"]
    assert not steps["Event"]["inputs"]["schema"]["additionalProperties"]
    print("Teams template checks passed")
