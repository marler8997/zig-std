#!/usr/bin/env python3
import json
import os
import sys
import tarfile
import tempfile
import urllib.request
import zipfile

INDEX_URL = "https://ziglang.org/download/index.json"
INDEX_FILE = "index.json"

def fetch_index():
    print(f"fetching {INDEX_URL}")
    new_data = urllib.request.urlopen(INDEX_URL).read()
    if os.path.exists(INDEX_FILE):
        with open(INDEX_FILE, "rb") as f:
            old_data = f.read()
        if old_data == new_data:
            print(f"{INDEX_FILE}: already up-to-date")
            return
        with open(INDEX_FILE, "wb") as f:
            f.write(new_data)
        print(f"{INDEX_FILE}: updated")
    else:
        with open(INDEX_FILE, "wb") as f:
            f.write(new_data)
        print(f"{INDEX_FILE}: newly fetched")


def load_index():
    if not os.path.exists(INDEX_FILE):
        fetch_index()
    with open(INDEX_FILE) as f:
        return json.load(f)


def list_releases():
    index = load_index()
    releases = [(entry.get("date", ""), key) for key, entry in index.items() if key != "master"]
    releases.sort()
    for date, key in releases:
        print(f"{date} | {key:10s}")


def get_archive_keys(entry):
    """Return keys that have a 'tarball' field, excluding 'bootstrap'."""
    skip = {"version", "date", "docs", "stdDocs", "notes", "bootstrap", "src"}
    return [k for k in entry if k not in skip and isinstance(entry[k], dict) and "tarball" in entry[k]]


def extract_std_files(archive_path):
    """Extract lib/std/ from an archive, return dict of {relative_path: bytes}."""
    files = {}
    if archive_path.endswith(".zip"):
        with zipfile.ZipFile(archive_path) as zf:
            for info in zf.infolist():
                if info.is_dir():
                    continue
                parts = info.filename.split("/", 1)
                if len(parts) < 2:
                    continue
                rel = parts[1]
                if rel.startswith("lib/std/"):
                    files[rel] = zf.read(info)
    else:
        with tarfile.open(archive_path) as tf:
            for member in tf.getmembers():
                if not member.isfile():
                    continue
                parts = member.name.split("/", 1)
                if len(parts) < 2:
                    continue
                rel = parts[1]
                if rel.startswith("lib/std/"):
                    f = tf.extractfile(member)
                    if f:
                        files[rel] = f.read()
    return files


def install_std_files(files, out_dir):
    print(f"writing {len(files)} files to {out_dir}")
    for rel_path, content in sorted(files.items()):
        out_path = os.path.join(out_dir, rel_path[len("lib/std/"):])
        os.makedirs(os.path.dirname(out_path), exist_ok=True)
        with open(out_path, "wb") as f:
            f.write(content)


def verify_std_matches(reference_files, reference_key, files, arch_key):
    ref_set = set(reference_files.keys())
    cur_set = set(files.keys())

    only_in_ref = ref_set - cur_set
    only_in_cur = cur_set - ref_set

    if only_in_ref:
        sys.exit(f"files in {reference_key} but not in {arch_key}:\n  " +
                 "\n  ".join(sorted(only_in_ref)))
    if only_in_cur:
        sys.exit(f"files in {arch_key} but not in {reference_key}:\n  " +
                 "\n  ".join(sorted(only_in_cur)))

    mismatched = []
    for path in sorted(ref_set):
        if reference_files[path] != files[path]:
            mismatched.append(path)

    if mismatched:
        sys.exit(f"files differ between {reference_key} and {arch_key}:\n  " +
                 "\n  ".join(mismatched))


def fetch_archive(entry, arch_key, cache_dir):
    url = entry[arch_key]["tarball"]
    ext = ".zip" if url.endswith(".zip") else ".tar.xz"
    archive_path = os.path.join(cache_dir, f"{arch_key}{ext}")
    if not os.path.exists(archive_path):
        fetching_path = archive_path + ".fetching"
        print(f"downloading {arch_key}")
        urllib.request.urlretrieve(url, fetching_path)
        os.rename(fetching_path, archive_path)
    return archive_path


def init_release(release_name, out_dir):
    index = load_index()
    if release_name not in index:
        sys.exit(f"error: unknown release '{release_name}', run './go ls' to see available releases.")

    entry = index[release_name]
    archive_keys = get_archive_keys(entry)
    if not archive_keys:
        sys.exit(f"no archives found for release {release_name}")
    # !!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!
    # !!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!
    # !!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!!
    # archive_keys = archive_keys[:2]  # TEMP: limit to 2 for faster iteration

    cache_dir = os.path.join("cache", release_name)
    os.makedirs(cache_dir, exist_ok=True)

    # Download and extract first archive
    first_key = archive_keys[0]
    first_archive = fetch_archive(entry, first_key, cache_dir)
    print(f"extracting lib/std/ from {first_key}")
    reference_files = extract_std_files(first_archive)
    install_std_files(reference_files, out_dir)

    # Verify all archives match
    print(f"verifying lib/std/ across {len(archive_keys)} archive(s)")
    for arch_key in archive_keys:
        archive_path = fetch_archive(entry, arch_key, cache_dir)
        print(f"  {arch_key}... ", end="", flush=True)
        files = extract_std_files(archive_path)
        verify_std_matches(reference_files, first_key, files, arch_key)
        print("ok")

    print("done")


def usage():
    sys.exit(
        """Usage: ./go <command>

Commands:
  ls              List available releases
  init <release> <out_dir>  Download archives, verify std matches, and copy files
  update          Fetch the latest index.json from ziglang.org
"""
    )


def main():
    args = sys.argv[1:]
    if not args:
        usage()

    cmd = args[0]
    if cmd == "update":
        fetch_index()
    elif cmd == "ls":
        list_releases()
    elif cmd == "init":
        if len(args) < 3:
            sys.exit("Usage: ./go init <release> <out_dir>")
        init_release(args[1], args[2])
    else:
        sys.exit(f"Unknown command: {cmd}")
        usage()


main()
