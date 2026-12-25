# Toml Config

Toml Config is a Go port of TomlConfigManager. It lets you read and write a TOML file using a Go struct.

## Overview

The library uses [BurntSushi/toml](https://github.com/BurntSushi/toml) to read and write TOML. You can access the settings through `config.Value`, call `config.Save()` after editing them, and call `config.Reload()` to read the file again.

## Getting Started

Install the package in a Go 1.25 or later project.

```sh
go get github.com/Altsync-Technology/Toml-Config-Manager-GO
```

### 1. Set up your configuration model

Define a struct for each section of the TOML file. Use exported fields and `toml` tags to set the key names.

```go
type General struct {
    Token string `toml:"token"`
}

type Root struct {
    General General `toml:"general"`
}
```

The corresponding TOML file looks like this.

```toml
[general]
token = "t"
```

### 2. Initialize the configuration

Keep the structs from the first example and add the following `main` function.

```go
package main

import (
    "fmt"
    "log"

    tomlconfig "github.com/Altsync-Technology/Toml-Config-Manager-GO"
)

func main() {
    config, err := tomlconfig.New[Root]().
        SetConfigRoot("config").
        SetFileName("config.toml").
        SetDefaults(func() Root {
            return Root{General: General{Token: "t"}}
        }).
        Build()
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println(config.FullPath())
}
```

`Build()` creates the directory and writes the defaults if the file is missing. Each load starts with fresh defaults, then applies the values in the file. A relative config root is resolved from the working directory. Call `UseProgramRoot()` before `Build()` to use the executable directory instead.

Use `Open()` to require an existing file. Use `Create(value)` to create a file without overwriting an existing one. Both return a config and an error.

### 3. Save and reload

To update the file, edit `Value` and call `Save()`. If you edit the file outside the program, call `Reload()`. A failed reload leaves the previous value in memory.

```go
config.Value.General.Token = "updated"
if err := config.Save(); err != nil {
    log.Fatal(err)
}
if err := config.Reload(); err != nil {
    log.Fatal(err)
}
```

### 4. Override settings and create directories

An environment variable named `General.Token` overrides the corresponding field on load. Use Go field names separated by dots. String, boolean, integer and floating-point fields are supported. Calling `Save()` writes the effective values, including overrides. Call `WithoutEnvironment()` on the builder to disable overrides.

Use the `tomlconfig:"dir"` tag on a string field to create the directory after loading its value.

```go
type Paths struct {
    Cache string `toml:"cache" tomlconfig:"dir"`
}
```

### 5. Edit an existing file without losing comments

For a model with a top-level integer field named `port`, the following edit changes only that key. Use `builder.Fields()` to iterate over the top-level TOML field names and Go types. Use `Edit` with `github.com/creachadair/tomledit` to preserve comments and unknown keys. Return `false, nil` from the callback to leave the file unchanged.

```go
err = config.Edit(func(doc *tomledit.Document) (bool, error) {
    return true, tomlconfig.SetField(doc, "port", 2222)
})
```

`SetField` updates a top-level scalar. For a successful edit, the library decodes the document into the configured type before replacing the file atomically and updating `Value`. Formatting may change.
