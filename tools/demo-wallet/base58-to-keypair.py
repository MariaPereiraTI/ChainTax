#!/usr/bin/env python3
"""Turns a base58 private key, as Phantom exports it, into the keypair file the
demo-wallet tool reads (a JSON array of 64 numbers, mode 0600).

    python3 base58-to-keypair.py OUTPUT_FILE

The key is typed at a hidden prompt. It is never printed, never passed as an
argument and never written anywhere but OUTPUT_FILE. The address of the key is
printed so you can check it is the wallet you meant. Keep OUTPUT_FILE outside
any git repository.
"""
import getpass
import json
import os
import sys

ALPHABET = "123456789ABCDEFGHJKLMNPQRSTUVWXYZabcdefghijkmnopqrstuvwxyz"


def decode(text):
    number = 0
    for char in text:
        number = number * 58 + ALPHABET.index(char)
    return number.to_bytes(max((number.bit_length() + 7) // 8, 1), "big")


def encode(raw):
    number = int.from_bytes(raw, "big")
    out = ""
    while number:
        number, rest = divmod(number, 58)
        out = ALPHABET[rest] + out
    return "1" * (len(raw) - len(raw.lstrip(b"\0"))) + out


def main():
    if len(sys.argv) != 2:
        sys.exit("usage: python3 base58-to-keypair.py OUTPUT_FILE")
    target = os.path.abspath(sys.argv[1])
    if os.path.exists(target):
        sys.exit(f"{target} already exists: not overwriting it")
    if os.path.isdir(os.path.join(os.path.dirname(target), ".git")):
        sys.exit("refusing to write a key inside a git repository")
    text = getpass.getpass("private key (base58, hidden): ") if sys.stdin.isatty() else sys.stdin.readline()
    try:
        raw = decode(text.strip())
    except ValueError:
        sys.exit("that is not base58")
    raw = raw.rjust(64, b"\0") if len(raw) < 64 else raw
    if len(raw) != 64:
        sys.exit("a Solana private key has 64 bytes; the one given does not")
    descriptor = os.open(target, os.O_WRONLY | os.O_CREAT | os.O_EXCL, 0o600)
    with os.fdopen(descriptor, "w") as handle:
        handle.write(json.dumps(list(raw)))
    print("written:", target)
    print("address:", encode(raw[32:]))


main()
