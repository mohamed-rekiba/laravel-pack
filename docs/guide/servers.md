# Servers

An app with no `window` block is a server. laravel-pack builds it into a binary that you copy to a server and run, as the framework's own server.

## What the build makes

By default, each binary target is a folder:

```text
dist/notes-1.2.0-linux-amd64/
  notes
  public/
```

Copy the whole folder to the server. To ship one file, set `assets.embed` to `true`. See [The assets folder](assets.md).

A server binary needs no CGO, so you can build it for any platform from any computer.

## Run it

```sh
./notes
```

With no arguments, the app serves over HTTP, on `127.0.0.1:8000` by default. To take connections from other computers, such as in a container, set the address in the environment:

```sh
SERVER_HOST=0.0.0.0 SERVER_PORT=8000 ./notes
```

With arguments, the app runs that console command and ends:

```sh
./notes migrate
```

Run the server under a process manager, such as systemd or your container platform, so it starts with the computer and restarts when it stops. To deploy a new version, replace the folder and restart the process.

## The data directory

The app's root, where the framework reads `.env`, `public/`, and `storage/`, is the data directory. For a server, it is `APP_BASE_PATH` when that is set, else the folder the app starts in.

On each start, the runtime library:

1. copies the assets folder to `public/` in the data directory, and writes only the files that changed. When the assets folder is that `public/`, such as when the app starts in its own target folder, it uses the folder as it is;
2. makes `storage/app` and `storage/logs`;
3. sets each env default of the config that the environment and `.env` do not set.

The data directory must be writable. In a read-only container, set `APP_BASE_PATH` to a writable volume.

## Settings and secrets

Give the app its secrets where it runs: in the environment, a systemd `EnvironmentFile`, a container secret, or `.env` in the data directory. This includes `APP_KEY` and `DATABASE_URL`. The binary holds only the env defaults of the config, which must not be secret. See [Security](security.md#settings-and-secrets).

## The host of the app

In production, the framework answers only the host of `APP_URL`, and answers `400` to a request for another host. Set `APP_URL` to the address that clients use, such as `https://notes.example.com`.
