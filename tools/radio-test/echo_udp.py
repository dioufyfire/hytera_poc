#!/usr/bin/env python3
"""Serveur d'écho UDP pour le test de latence : python3 echo_udp.py [port]"""
import socket
import sys

port = int(sys.argv[1]) if len(sys.argv) > 1 else 50000
sock = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
sock.bind(("0.0.0.0", port))
print(f"écho UDP sur le port {port}", flush=True)
while True:
    data, addr = sock.recvfrom(2048)
    sock.sendto(data, addr)
