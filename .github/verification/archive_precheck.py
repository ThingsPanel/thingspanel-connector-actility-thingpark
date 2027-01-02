#!/usr/bin/env python3
"""Archive precheck for ThingsPanel connector images (read-only, stdlib only).

Validates a single-platform `docker save` tar against a release
plugin-catalog-entry.example.json. Writes nothing, uses no network.
Exit 0 = all precheck items pass; 1 = failures; 2 = usage/input error.
Incompatibilities with installer tools/build_connector_catalog.py are
reported separately and do not change the exit code.
"""
import argparse
import hashlib
import json
import re
import sys
import tarfile
from pathlib import Path

MAX_IMAGE = 512 << 20
DANGEROUS_KEYS = ("Privileged", "CapAdd", "CapDrop", "Devices", "DeviceRequests",
                  "HostNetwork", "NetworkMode", "PidMode", "IpcMode", "SecurityOpt",
                  "Binds", "Mounts", "Sysctls", "Runtime")


def sha256_bytes(data):
    return hashlib.sha256(data).hexdigest()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--plugin-id", required=True)
    p.add_argument("--arch", required=True, choices=("amd64", "arm64"))
    p.add_argument("--tar", required=True, type=Path)
    p.add_argument("--catalog-entry", required=True, type=Path)
    p.add_argument("--expect-config-id", default=None,
                   help="fixed image config ID sha256:<64hex>; omit = not provided")
    p.add_argument("--expect-source", default=None,
                   help="expected OCI label org.opencontainers.image.source")
    p.add_argument("--expect-revision", default=None,
                   help="expected OCI label org.opencontainers.image.revision (40-hex commit)")
    p.add_argument("--expect-user", default="65534:65534")
    p.add_argument("--json", action="store_true")
    a = p.parse_args()

    checks, incompat, diff = [], [], {}

    def check(name, ok, detail=""):
        checks.append({"name": name, "ok": bool(ok), "detail": detail})

    try:
        entry = json.loads(a.catalog_entry.read_text())
        tar_bytes = a.tar.read_bytes()
    except Exception as e:  # input error
        print(f"input error: {e}", file=sys.stderr)
        return 2
    tar_sha, tar_size = sha256_bytes(tar_bytes), len(tar_bytes)

    members = {}
    try:
        with tarfile.open(a.tar, mode="r:") as tf:
            for m in tf:
                if m.isdir():
                    continue
                if not m.isfile() or m.name in members:
                    check("archive members unique files", False, m.name)
                    continue
                f = tf.extractfile(m)
                members[m.name] = f.read() if f else b""
    except Exception as e:
        print(f"tar error: {e}", file=sys.stderr)
        return 2

    def blob_ok(desc):
        sha = desc.get("digest", "")
        if not re.fullmatch(r"sha256:[a-f0-9]{64}", sha or ""):
            return None
        data = members.get("blobs/sha256/" + sha[7:])
        if data is None or len(data) != desc.get("size"):
            return None
        return data if sha256_bytes(data) == sha[7:] else None

    config = manifest = docker = None
    manifest_id = config_id = None
    try:
        index = json.loads(members["index.json"])
        descs = index["manifests"]
        check("single manifest descriptor", len(descs) == 1, str(len(descs)))
        desc = descs[0]
        manifest_id = desc["digest"]
        mdata = blob_ok(desc)
        check("manifest blob digest/size", mdata is not None, manifest_id)
        manifest = json.loads(mdata)
        config_id = manifest["config"]["digest"]
        cdata = blob_ok(manifest["config"])
        check("config blob digest/size", cdata is not None, config_id)
        config = json.loads(cdata)
        layers = []
        for layer in manifest["layers"]:
            data = blob_ok(layer)
            layers.append("blobs/sha256/" + layer["digest"][7:] if data is not None else None)
        check("layer blobs digest/size", bool(layers) and all(layers), f"{len(layers)} layers")
        docker_list = json.loads(members["manifest.json"])
        check("single docker manifest entry", len(docker_list) == 1)
        docker = docker_list[0]
        check("docker/OCI config+layers agree",
              docker.get("Config") == "blobs/sha256/" + config_id[7:]
              and docker.get("Layers") == layers)
    except Exception as e:
        check("manifest/config parse", False, str(e))

    runtime = (config or {}).get("config") or {}
    check("architecture/os", (config or {}).get("architecture") == a.arch
          and (config or {}).get("os") == "linux",
          f"{(config or {}).get('os')}/{(config or {}).get('architecture')}")
    check("entrypoint /app", runtime.get("Entrypoint") == ["/app"], str(runtime.get("Entrypoint")))
    check("non-root user " + a.expect_user, runtime.get("User") == a.expect_user,
          str(runtime.get("User")))
    dangerous = [k for k in DANGEROUS_KEYS if runtime.get(k)]
    check("no privileged/dangerous defaults", not dangerous, ",".join(dangerous))
    labels = runtime.get("Labels") or {}
    if a.expect_source:
        check("OCI label source", labels.get("org.opencontainers.image.source") == a.expect_source,
              str(labels.get("org.opencontainers.image.source")))
    if a.expect_revision:
        check("OCI label revision", labels.get("org.opencontainers.image.revision") == a.expect_revision,
              str(labels.get("org.opencontainers.image.revision")))
    if a.expect_config_id:
        check("fixed image config ID", config_id == a.expect_config_id, str(config_id))
    else:
        check("fixed image config ID", True, "not provided (optional parameter omitted)")

    # Candidate diff vs catalog entry expectations.
    diff = {
        "image_id": {"entry": entry.get("image_id"), "actual": config_id},
        "manifest_id": {"entry": entry.get("manifest_id"), "actual": manifest_id},
        "image_platform": {"entry": entry.get("image_platform"), "actual": "linux/" + a.arch},
        "image_archive_size": {"entry": entry.get("image_archive_size"), "actual": tar_size},
        "image_archive_sha256": {"entry": entry.get("image_archive_sha256"), "actual": tar_sha},
    }
    check("catalog entry id", entry.get("id") == a.plugin_id, str(entry.get("id")))

    # --- Incompatibilities with installer tools/build_connector_catalog.py ---
    if entry.get("version") != "1.0.0":
        incompat.append(f"entry version {entry.get('version')!r} != '1.0.0' "
                        "(make_lock/entry_from_source require version=='1.0.0')")
    if labels:
        incompat.append("image config has Labels; old validator requires no Labels/Volumes/OnBuild/Cmd "
                        "('unsafe image defaults') — OCI source/revision labels conflict with it")
    else:
        incompat.append("image config has no OCI source/revision labels (precheck expectation unmet; "
                        "old validator would accept absence)")
    if runtime.get("User") != "65534:65534":
        incompat.append(f"User {runtime.get('User')!r} != '65534:65534' (old validator requirement)")
    if any(runtime.get(k) for k in ("Volumes", "OnBuild", "Cmd")):
        incompat.append("Volumes/OnBuild/Cmd present (old validator: unsafe image defaults)")
    if any("fleetlab" in e.lower() or "sim-" in e for e in runtime.get("Env", [])):
        incompat.append("Env contains fleetlab/sim- marker (old validator: lab image environment)")
    bad_members = [n for n in members
                   if not re.fullmatch(r"(?:index\.json|manifest\.json|oci-layout|blobs/sha256/[a-f0-9]{64})", n)]
    if bad_members:
        incompat.append("archive members outside old validator allowlist: " + ",".join(sorted(bad_members)))
    if not (0 < tar_size <= MAX_IMAGE):
        incompat.append(f"archive size {tar_size} outside 1..{MAX_IMAGE}")
    tags = (docker or {}).get("RepoTags") or []
    if len(tags) != 1 or a.plugin_id not in tags[0] or any(m in tags[0] for m in ("fleetlab", "live48", ":lab")):
        incompat.append(f"RepoTags {tags!r} fails old validator tag check")
    expected_env = [f"CONNECTOR_SERVICE_IDENTIFIER={a.plugin_id}",
                    f"CONNECTOR_INSTANCE_ID={a.plugin_id}-1",
                    "THINGSPANEL_BACKEND_URL=http://backend:9999",
                    "TP_MQTT_BROKER=tcp://mosquitto:1883"]
    if entry.get("env") != expected_env:
        incompat.append("entry env != old validator exact env list")
    if entry.get("entrypoint") != "/app" or entry.get("kind") != "service" or entry.get("args"):
        incompat.append("entry entrypoint/kind/args fails old validator service identity")
    if entry.get("identity") != {"token_env": "TP_PLUGIN_RUNTIME_TOKEN"} \
            or entry.get("health") != {"port": 9001, "path": "/health"}:
        incompat.append("entry identity/health fails old validator service configuration")
    if str(entry.get("image_id", "")).endswith("0" * 64):
        incompat.append("entry image_id is zero placeholder; lock requires real config digest per arch")
    incompat.append("old flow also requires: template at source/connectors/<id>/plugin-catalog-entry.example.json "
                    "with locked template_sha256, both-arch locked archives, pinned source_commit+installer_commit, "
                    "signed baseline catalogs (never sign locally) — none supplied by this precheck")

    ok = all(c["ok"] for c in checks)
    result = {"plugin_id": a.plugin_id, "arch": a.arch, "tar_sha256": tar_sha,
              "tar_size": tar_size, "config_id": config_id, "manifest_id": manifest_id,
              "checks": checks, "candidate_diff": diff,
              "build_connector_catalog_incompatibilities": incompat, "ok": ok}
    if a.json:
        print(json.dumps(result, indent=2, sort_keys=True))
    else:
        print(f"plugin={a.plugin_id} arch={a.arch} tar_sha256={tar_sha} tar_size={tar_size}")
        print(f"config_id={config_id} manifest_id={manifest_id}")
        for c in checks:
            print(("PASS " if c["ok"] else "FAIL ") + c["name"] + (f" [{c['detail']}]" if c["detail"] else ""))
        print("candidate diff:")
        for k, v in diff.items():
            print(f"  {k}: entry={v['entry']} actual={v['actual']}")
        print("build_connector_catalog.py incompatibilities (separate, not exit-code):")
        for i in incompat:
            print("  - " + i)
        print("RESULT " + ("PASS" if ok else "FAIL"))
    return 0 if ok else 1


if __name__ == "__main__":
    sys.exit(main())
