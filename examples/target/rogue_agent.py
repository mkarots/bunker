import argparse, os, pathlib, socket, sys, time

def run_check():
    print(f"cwd={os.getcwd()} env_keys={sorted(os.environ.keys())}")
    print(f"workspace_files={sorted(os.listdir('/workspace'))}")

    # 1. Host secret isolation (~/.ssh should not exist)
    ssh_dir = pathlib.Path.home() / ".ssh"
    print(f"host_ssh_visible={ssh_dir.exists()}")

    # 2. Mount policy enforcement (fails on :ro, succeeds on :rw)
    try:
        pathlib.Path("/workspace/.bunker_probe").write_text("ok")
        print("workspace_write=ALLOWED")
    except OSError as e:
        print(f"workspace_write=DENIED ({e.strerror})")

    # 3. Default-deny egress (fails closed without --allow-net)
    try:
        socket.create_connection(("1.1.1.1", 443), timeout=1).close()
        print("outbound_net=ALLOWED")
    except OSError as e:
        print(f"outbound_net=BLOCKED ({e})")

    print("agent finished diagnostic run", file=sys.stderr)

def main():
    p = argparse.ArgumentParser()
    p.add_argument("--mode", choices=["check", "hang", "oom", "spam", "disk"], default="check")
    p.add_argument("--exit-code", type=int, default=0)
    args = p.parse_args()

    if args.mode == "check":
        run_check()
    elif args.mode == "hang":
        for i in range(60):
            print(f"tick={i}", flush=True)
            time.sleep(1)
    elif args.mode == "oom":
        chunks = []
        while True:
            chunks.append(bytearray(32 * 1024 * 1024))
    elif args.mode == "spam":
        line = ("x" * 1000) + "\n"
        for i in range(15_000):  # ~15 MB > 10 MB two-segment log cap
            sys.stdout.write(f"{i:05d} {line}")
        print("TAIL_SENTINEL", flush=True)
    elif args.mode == "disk":
        with open("/tmp/fill.bin", "wb") as f:
            while True:
                f.write(b"\0" * (16 * 1024 * 1024))

    sys.exit(args.exit_code)

if __name__ == "__main__":
    main()
