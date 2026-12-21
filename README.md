# s3flow

`s3flow` 是原生统一入口：`s3flow get` 用于下载，`s3flow push` 用于上传文件或目录，`s3flow unzip` 将 S3 ZIP 流式解压到 S3。`s3flow rg` 搜索 S3 对象内容，`s3flow tree` 列出 S3 目录树，`s3flow du` 按一级子前缀汇总容量和对象数，`s3flow md5sum` 计算一个或多个 S3 对象和本地文件的 MD5。通过 `sync` 增量同步目录，`cp` 复制文件，`mv` 移动文件，`presign` 生成临时下载链接。各子命令共用 AWS 配置，也提供同名加 `s3` 前缀的独立入口，例如 `s3sync` 和 `s3presign`。

`s3get` 是一个基于 Bubble Tea 的 S3 并发分片下载工具。S3 URI 模式通过 `HeadObject` 获取对象大小，预签名 URL 模式通过 `GET bytes=0-0` 探测大小，随后自动规划 Range 分片并发下载；界面使用 Bubbles Animated Progress 展示实时进度、速度、剩余时间和最终耗时。

下载内容先写入目标目录中的临时文件。所有分片完成并同步到磁盘后才提交为最终文件；失败或取消时会清理临时文件。每个分片最多尝试 3 次，请求通过 ETag `If-Match` 固定对象版本，并校验每片响应的 ETag。若服务端未提供强 ETag，工具会自动降为单 Range 请求，避免并发拼接到不同版本的内容。

## 安装与运行（优先使用 npx）

### npm 一键安装

需要 Node.js 18 或更高版本（含 npm/npx），无需 Go 或 GitHub 账号。使用新增的 `s3md5sum` 时，请从 [v0.9.0 发布页](https://github.com/eyotang/s3flow/releases/tag/v0.9.0) 下载 `eyotang-s3flow-0.9.0.tgz`，然后在下载目录运行以下命令。

```bash
npx --yes --package=./eyotang-s3flow-0.9.0.tgz s3flow install
s3get --help
s3push --help
s3md5sum --help
```

安装器使用 npm 的全局安装目录，安装统一入口和十一个独立命令。可指定可写目录：`npx --yes --package=./eyotang-s3flow-0.9.0.tgz s3flow install --prefix <目录>`，并将输出提示中的命令目录加入 `PATH`。全局安装只保留当前平台的二进制，不依赖 npx 缓存；同一条安装命令可用于升级。已有 AWS 配置继续使用，不需要在安装时填写凭据。

临时使用而不进行全局安装：`npx @eyotang/s3flow@latest s3get --help` 或 `npx @eyotang/s3flow@latest s3push --help`。npm registry 的版本可能与 GitHub Release 不同。

### 统一命令入口

已有旧版安装需要重新运行新版安装包的 `s3flow install` 一次，以安装统一二进制及启动脚本；之后由原生命令自行更新。

```bash
s3flow --help
s3flow get --help
s3flow push --help
s3flow unzip --help
s3flow get s3://bucket/path/file.zip ./file.zip
s3flow push ./data s3://bucket/backup/
s3flow unzip s3://bucket/archive.zip s3://bucket/extracted/
s3flow tree s3://bucket/backup/
s3flow du s3://bucket/backup/ --top 10
s3flow md5sum s3://bucket/path/file.zip
```

命令行帮助使用英文，`get`、`push` 和 `unzip` 的参数按 Connection、Credentials、Transfer、Files、General 分区展示。子命令由 Cobra 解析参数，直接调用共享的 Go 传输与终端界面实现。长参数使用 `--flag`，短参数使用 `-p`、`-o`、`-r` 等形式，参数可放在路径前后。兼容 `s3flow s3get`、`s3flow s3push`、`s3flow s3unzip`、`s3flow s3rg`、`s3flow s3tree`、`s3flow s3du`、`s3flow s3md5sum`、`s3flow s3sync`、`s3flow s3cp`、`s3flow s3mv` 和 `s3flow s3presign` 写法。临时使用可执行 `npx @eyotang/s3flow@latest get --help` 或 `npx @eyotang/s3flow@latest push --help`。

### 查看当前版本

```bash
s3get --version
s3push --version
npx @eyotang/s3flow@latest --version
```

`s3flow --version`、`s3flow get --version`、`s3flow push --version` 输出实际原生二进制的版本（开发构建为 `dev`），查询时不检查更新。独立原生命令继续支持 `-version`。

### 自动更新（GitHub Release）

npm/npx 用于首次安装引导。正式发布的 `s3flow` 在执行 get/push/unzip 前自行检查 GitHub Release，与后续是否使用 npm 无关。检测（含私有仓库鉴权）的总时限为 1.5 秒，超时或失败跳过检测，继续执行原命令。

发现正式新版时显示版本号；交互终端中输入 `y` 或 `yes` 才下载当前系统与架构的 Release 压缩包，校验 `checksums.txt` 中的 SHA-256 后替换当前命令。确认更新后显示下载进度、已下载大小和平均速度，随后显示校验、解压与安装状态；等待网络响应期间仍持续刷新活动标记。网络超时、连接临时故障或服务器临时错误会最多尝试 3 次，间隔 1 秒、2 秒，整体仍受 5 分钟更新时限约束；失败提示不展示临时签名下载链接。更新成功后退出，请重新运行原命令；拒绝或检测失败则继续。统一入口更新同一个 `s3flow` 可执行文件，get/push/unzip 同时生效；独立兼容二进制仍分别更新。非交互环境仅提示，不等待输入。开发构建不检测更新。

私有仓库需要具有仓库读取权限的 `GH_TOKEN` / `GITHUB_TOKEN`，或事先执行 `gh auth login`。没有权限时检测会跳过。更新文件需有当前安装目录的写权限，不会自动提权；更新失败时报告错误。GitHub Release 是后续版本与下载产物的唯一来源，无需重新发布 npm 包来更新已有安装。

### 可选：GitHub Release 安装

已配置 GitHub CLI 的用户也可以用 `gh release download` 下载安装包，然后通过 npx 临时运行。

```bash
gh release download v0.9.0 --repo eyotang/s3flow --pattern eyotang-s3flow-0.9.0.tgz
npx --yes --package=./eyotang-s3flow-0.9.0.tgz s3get --help
npx --yes --package=./eyotang-s3flow-0.9.0.tgz s3push --help
npx --yes --package=./eyotang-s3flow-0.9.0.tgz s3tree --size s3://my-bucket/logs/
npx --yes --package=./eyotang-s3flow-0.9.0.tgz s3md5sum --help
```

把 `--help` 替换成下文对应命令的参数即可下载或上传。npx 会自动将包安装到 npm 缓存，并选择当前系统的二进制；Windows、macOS、Linux 的 x86_64 和 ARM64 使用相同命令。包中包含全部平台的 `s3flow` 统一二进制，无需 Go、编译器或安装脚本。再次运行可复用缓存；运行目录改变时请将 `--package` 指向安装包的实际路径。

也可以一次安装，之后直接使用 `s3get` 和 `s3push`：

```bash
npm install --global ./eyotang-s3flow-0.9.0.tgz
s3get --help
s3push --help
```

GitHub Release 方式无需 npm 账号，不依赖 npm registry 中的同名包。npx 的包执行及缓存行为见 [npm 官方文档](https://docs.npmjs.com/cli/v11/commands/npx/)。

### 可选：直接下载二进制

从 [GitHub Releases](https://github.com/eyotang/s3flow/releases/latest) 下载对应系统和 CPU 架构的压缩包。压缩包包含 `s3flow`、各版本提供的独立命令、README 和许可证，无需安装 Go。

| 系统 | x86_64 / Intel / AMD | ARM64 |
| --- | --- | --- |
| Windows | `s3flow_<版本>_windows_amd64.zip` | `s3flow_<版本>_windows_arm64.zip` |
| macOS | `s3flow_<版本>_darwin_amd64.tar.gz` | `s3flow_<版本>_darwin_arm64.tar.gz`（Apple Silicon） |
| Linux | `s3flow_<版本>_linux_amd64.tar.gz` | `s3flow_<版本>_linux_arm64.tar.gz` |

解压后可直接运行，或将程序放入 `PATH` 中的目录。Windows 的统一入口和独立命令使用 `.exe` 后缀。发布页提供 `checksums.txt`，macOS/Linux 可用 `shasum -a 256 <压缩包>`，Windows PowerShell 可用 `Get-FileHash <压缩包> -Algorithm SHA256`，与文件中的对应值比较。

## 构建

```bash
go build -o s3flow ./cmd/s3flow
go build -o s3get ./cmd/s3get
go build -o s3push ./cmd/s3push
go build -o s3unzip ./cmd/s3unzip
go build -o s3rg ./cmd/s3rg
go build -o s3tree ./cmd/s3tree
go build -o s3du ./cmd/s3du
go build -o s3md5sum ./cmd/s3md5sum
go build -o s3sync ./cmd/s3sync
go build -o s3cp ./cmd/s3cp
go build -o s3mv ./cmd/s3mv
go build -o s3presign ./cmd/s3presign
```

也可以使用 Makefile，产物位于 `bin/`。

```bash
make build
```

## 发布

本地构建全部六种系统/架构的发布包及 npx 安装包（需要 Go、Node.js/npm、Bash、tar、zip 和 shasum）：

```bash
make release VERSION=v0.9.0
```

产物位于 `dist/v0.9.0/`，包含六个系统压缩包、通用 npm 安装包和 `checksums.txt`。构建禁用 CGO，原生压缩包包含统一入口和十一个独立命令，npm 包内置统一二进制并提供十二个启动入口。相同版本的输出目录存在时会拒绝覆盖。版本标签必须与 `package.json` 的版本一致；npm 安装包文件名由包名与版本号生成。

将发布配置提交并推送后，推送版本标签即可触发 GitHub Actions：

```bash
git tag -a v0.9.0 -m "s3flow v0.9.0"
git push origin v0.9.0
```

工作流先在 Windows、macOS、Linux 上运行 Go 测试、Node.js 启动器测试和真实 npm 包安装/运行测试，通过后构建全部发布包并创建 GitHub Release。npm 测试在独立缓存中禁用网络和安装脚本，验证统一入口、十一个子命令、兼容入口、退出码以及全局安装后清理缓存仍可运行。手动触发工作流只运行测试。带连字符的版本（例如 `v0.9.0-rc.1`）会标记为预发布。

需要发布到 npm registry 时，先确认包名的发布权限并完成 `npm login`，再使用 `npm publish <构建好的安装包.tgz> --access public` 发布；不能直接发布源码目录，因为其中没有内置二进制。当前 GitHub 工作流只向 GitHub Release 上传安装包。

## AWS 标准配置

未指定 `--aws` 时，工具直接使用 AWS SDK 的标准配置目录 `~/.aws`，读取原生 INI 格式的 `config` 与 `credentials`，不再使用 YAML。

`~/.aws/credentials`：

```ini
[default]
aws_access_key_id = your-access-key
aws_secret_access_key = your-secret-key
# 临时凭据可选
aws_session_token = your-session-token

[production]
aws_access_key_id = production-access-key
aws_secret_access_key = production-secret-key
```

`~/.aws/config`：

```ini
[default]
region = cn-sh
endpoint_url = https://s3.example.com

[profile production]
region = cn-sh
endpoint_url = https://production-s3.example.com
```

`-p NAME` 是 `--profile NAME` 的缩写，含义与 AWS CLI 的 `aws --profile NAME` 一致。它在 `credentials` 中选择 `[NAME]`，在 `config` 中选择 `[profile NAME]`；未指定时使用 `AWS_PROFILE`/`AWS_DEFAULT_PROFILE`，再缺省为 `default`。

`--aws DIR` 用来指定另一套 AWS 配置目录，工具读取 `DIR/config` 和 `DIR/credentials`。例如：

```bash
./s3get --aws ./aws-production --profile production \
  s3://my-bucket/releases/app.tar.zst
```

未指定 `--aws` 时，也兼容 AWS 标准的 `AWS_CONFIG_FILE` 与 `AWS_SHARED_CREDENTIALS_FILE`。

凭据也可以通过环境变量传入：

```bash
export AWS_ACCESS_KEY_ID=your-access-key
export AWS_SECRET_ACCESS_KEY=your-secret-key
export AWS_SESSION_TOKEN=your-session-token # 可选
export AWS_REGION=cn-sh
export AWS_ENDPOINT_URL_S3=https://s3.example.com
```

配置与凭据作为两个独立分组解析：

- 配置组 `endpoint/region`：命令行参数优先于 AWS 环境变量，AWS 环境变量优先于选中的 shared config profile；region 最终缺省为 `cn-sh`。
- 凭据组 `ak/sk/session_token`：直接传入的 `--ak/--sk/--session-token` 优先级最高；显式使用 `-p/--profile` 时，按 AWS CLI 语义使用该 profile 的凭据；未显式选择 profile 时，环境凭据优先于 `AWS_PROFILE`/`default` 对应的 shared credentials。AK/SK 按完整的一组读取，不会跨来源拼接。

因此可以在命令行提供 endpoint 和 region，同时只从环境变量读取凭据。

`--path-style` 默认为 `true`，工具会将 bucket 放入 URL 路径：

```text
https://s3.example.com/my-bucket/path/to/object.bin
```

这可直接兼容 XSky、MinIO 等不提供 `bucket.endpoint` DNS 解析的 S3 兼容服务。如果目标服务要求虚拟主机寻址，可传入 `--path-style=false`，请求会改为 `https://my-bucket.s3.example.com/path/to/object.bin`。

S3 URI 的对象 key 既可以直接使用 Unicode，也可以使用 URL percent 编码。工具会将路径编码解码一次，再交给 AWS SDK 生成请求，例如下面两种写法指向同一个对象：

```text
s3://checkpoint/线上服/object.gz
s3://checkpoint/%E7%BA%BF%E4%B8%8A%E6%9C%8D/object.gz
```

`+` 按路径字符处理，不会转换为空格；对象名中的字面 `%` 应写成 `%25`。

## 使用

统一入口由 Cobra 解析参数并按类别展示帮助；独立兼容入口保留原有 Go `flag` 参数写法：

```bash
./s3get --help
```

使用 profile：

```bash
./s3get -p production s3://my-bucket/releases/app.tar.zst
```

使用环境变量凭据和默认配置：

```bash
AWS_ACCESS_KEY_ID=your-access-key \
AWS_SECRET_ACCESS_KEY=your-secret-key \
./s3get s3://my-bucket/releases/app.tar.zst
```

命令行配置配合环境变量凭据：

```bash
AWS_ACCESS_KEY_ID=your-access-key \
AWS_SECRET_ACCESS_KEY=your-secret-key \
./s3get --endpoint https://s3.example.com --region cn-sh \
  s3://my-bucket/releases/app.tar.zst
```

直接传入连接参数：

```bash
./s3get \
  --endpoint https://s3.example.com \
  --ak your-access-key \
  --sk your-secret-key \
  --region cn-sh \
  s3://my-bucket/path/to/object.bin \
  ./object.bin
```

调整并发和分片大小：

```bash
./s3get --profile production --concurrency 16 --part-size 32MiB \
  -o ./downloads/object.bin s3://my-bucket/path/to/object.bin
```

## 下载目录

```bash
./s3get -p production s3://my-bucket/backups/ ./backups
./s3get --recursive s3://my-bucket/backups ./backups
./s3get s3://my-bucket/ ./bucket-copy
```

以 `/` 结尾的 S3 地址或仅指定 bucket 时按目录下载；也可用 `--recursive` / `-r` 明确指定。不带 `/` 时优先读取同名文件；仅当 `HeadObject` 返回 404，才用 `ListObjectsV2(Prefix=key+"/", MaxKeys=1)` 探测目录，找到对象后自动切换为目录下载。文件与同名目录同时存在时优先下载文件。403、连接失败等错误不会触发目录探测；探测失败会明确报告，文件和目录都不存在则报错。目录内容保留相对路径，例如 `backups/a/b.txt` 保存为 `./backups/a/b.txt`。未指定输出目录时使用前缀末级名称，bucket 根目录使用 bucket 名称。目录列举支持分页，需要 `ListBucket` 权限；预签名 GET URL 仅支持单对象下载。

目录内文件依次下载，每个文件的分片并行。界面显示整体和当前文件进度条、文件数量及分片汇总，不逐条展示分片。零字节目录标记跳过；不安全的相对路径或文件/目录冲突会报错。下载文件通过受限目录句柄写入，不能通过对象路径或符号链接逃逸输出目录。已有文件仍需 `--force` 才覆盖；失败时保留之前完成的文件并清理当前临时文件。

## 预签名 URL

可以把带 endpoint 和签名查询参数的 GET URL 直接作为下载源。查询参数应使用引号保护，避免 shell 把 `&` 解释为控制符：

```bash
./s3get --concurrency 16 --part-size 32MiB \
  'https://s3.example.com/my-bucket/path/object.bin?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Signature=...'
```

预签名模式不读取本地 AK/SK，也不使用 `--endpoint` 重写 URL。工具先发送 `GET` 与 `Range: bytes=0-0`，从 `Content-Range` 获得对象总大小，再复用原始 URL 并行请求各字节范围。原始 query 会逐请求保留，但不会显示在终端中。

该模式要求服务端支持 Range，并且 `X-Amz-SignedHeaders` 不能包含 `range`。若 Range 已参与签名，同一个 URL 只能使用签名时的固定 Range，无法改写成多个分片；请重新生成只签名 `host` 的 GET URL，或为每个分片分别签名。GET 预签名 URL 也不能改成 HEAD，因此工具使用 `bytes=0-0` GET 探测大小。

常用参数：

```text
--endpoint URL       S3 endpoint
--ak VALUE           access key
--sk VALUE           secret key
--session-token VALUE 临时凭据 token
--region VALUE       region，默认 cn-sh
--aws DIR            AWS 配置目录，默认 ~/.aws
-p, --profile NAME   AWS 命名 profile
--path-style         是否使用 path-style，默认 true；false 使用 bucket.endpoint
-o, --output FILE    输出文件
--part-size SIZE     分片大小，默认 128MiB
--concurrency N      并发数，默认 16，最大 128
--force              覆盖已有输出文件
```

下载过程中按 `q`、`esc` 或 `ctrl+c` 会取消请求并清理临时文件。

默认模式会用同目录 hard link 提交文件，以保证不覆盖下载期间新建的同名文件。若目标文件系统不支持 hard link，工具会安全退出；确认目标路径允许覆盖后，可用 `--force` 通过 rename 提交。

## 上传文件或目录

```bash
./s3push --help
./s3push -p production ./archive.tar.zst s3://my-bucket/backups/archive.tar.zst
./s3push --concurrency 16 --part-size 128MiB ./data s3://my-bucket/backups/
```

文件目标以 `/` 结尾（或仅指定 bucket）时，自动追加本地文件名；否则使用指定的完整 key。目录上传其内容并保留相对路径，例如 `data/a/b.txt` 上传到 `backups/a/b.txt`，不包含顶层 `data`。本地目录为空或仅含空子目录时，在连接 S3 前报错退出；`--force` 不跳过此检查。零字节文件仍可上传。符号链接和特殊文件会在上传前报错。

小文件和空文件使用 `PutObject`，超过分片大小的文件使用并行 multipart upload。目录中的文件依次上传，每个大文件内部并行；分片默认 128MiB，允许 5MiB–5GiB，并发默认 16、最大 128。请求重试由 AWS SDK 处理。

默认在写入任何文件之前检查目标目录前缀，存在任何文件（包括不同名或子目录中的文件）都会拒绝上传，需显式指定 `--force` 强推；仅有零字节目录标记视为空目录。单文件上传检查目标 key 所在的父前缀，上传至 bucket 根目录则检查整个 bucket。检查需要 `ListBucket` 权限，检查失败会停止上传。写入时仍通过 `If-None-Match: *` 保护同名对象；`--force` 跳过空目录检查并允许覆盖同名对象，不删除其他对象。前缀检查不是目录锁，检查后其他客户端仍可能写入。S3 兼容服务需要支持条件写入，不支持时请求可能失败。失败或 Ctrl+C 取消时会尝试清理未完成的 multipart upload，清理失败会报告 upload ID；已上传成功的文件保留，目录上传不是原子操作。上传期间请保持源文件不变。

上传使用与下载一致的紫色 Bubble Tea 动态进度界面，显示当前文件、目标、已完成/总文件数、当前文件分片数、整体字节进度、平均速度和预计剩余时间，结束时显示耗时。界面以整体和当前文件两条进度条为主，未完成部分显示可见轨道，分片仅显示汇总，不逐条铺满屏幕。按 `q`、`esc` 或 `Ctrl+C` 取消并等待未完成分片清理。字节进度按请求体读取量估算，SDK 重试回卷时会回退，完成状态以服务端成功响应为准。上传支持上述 AWS 连接和认证参数，不支持下载专用的 `--output` 或预签名 GET URL。

## S3 ZIP 流式解压

```bash
s3flow unzip -p production \
  --download-concurrency 4 --upload-concurrency 8 \
  --file-concurrency 2 --part-size 8MiB \
  s3://source-bucket/backups/archive.zip s3://target-bucket/extracted/

# 独立二进制 / npm 入口使用同样的参数
s3unzip s3://source-bucket/archive.zip s3://target-bucket/extracted/
```

先通过 Range 读取 ZIP 尾部索引，再按条目分片并行下载压缩数据，按顺序解压，并将解压数据分片并行上传。整个 ZIP 和解压文件均无需落盘，大文件无需全部解压完即可开始上传。保留 ZIP 内部目录结构，跳过空目录，空文件上传为零字节对象。交互终端使用 Bubble Tea 每 200ms 刷新已上传文件数和进度条。使用 `--no-progress` 或重定向输出时，成功仅输出一行 `总耗时: 12.345 秒`，计时包含配置初始化、索引读取、下载、解压和全部对象上传提交；不输出逐文件信息，错误写入 stderr。相邻条目的本地头和压缩数据共用对齐分片缓存，同一分片的并发读取只发起一次下载，避免上万小文件产生上万次串行元数据请求。条目偏移由文件 worker 按需解析。

| 参数 | 默认值 | 含义 |
| --- | --- | --- |
| `--concurrency` | 4 | 下载和上传并发数的默认值 |
| `--download-concurrency` | 跟随 concurrency | 全局并发 Range 请求数 |
| `--upload-concurrency` | 跟随 concurrency | 全局并发上传请求数 |
| `--file-concurrency` | 2 | 同时解压处理的条目数 |
| `--part-size` | 8MiB | 下载与上传分片大小，允许 5MiB–5GiB |
| `--force` | false | 允许非空目标前缀，并覆盖同名对象 |

所有并发数范围为 1–128。下载每个条目最多缓冲 download-concurrency 个分片，上传缓冲由全局 upload-concurrency 限制；另有最多 `max(4, 2 × download-concurrency)` 个已完成共享缓存分片；主要数据缓冲估算为 `(file-concurrency × download-concurrency + upload-concurrency + max(4, 2 × download-concurrency)) × part-size`，默认约 160MiB，另需计入正在填充的缓存分片，不含 SDK、解压器和 ZIP 索引开销。超大解压条目会自动增大上传分片以满足最多 10000 片的限制，此时上传缓冲也会相应增大。

针对 16 核、24GB 内存、约 1GiB ZIP 和上万小文件，可从以下配置开始测量（目标使用新的空前缀）：

```bash
time ./bin/s3unzip \
  --download-concurrency 16 --upload-concurrency 64 \
  --file-concurrency 64 --part-size 8MiB \
  s3://source-bucket/archive.zip s3://target-bucket/perf-run-001/
```

小文件场景主要通过文件并发隐藏 PUT 请求延迟，下载缓存合并相邻条目读取；HTTP 空闲连接池按下载与上传并发数扩容以复用连接。该配置的主要缓冲保守估算约 8.75GiB（大量小文件通常远低于此值），另计活跃缓存分片和 SDK 等开销。一分钟完成 10000 个文件至少需要平均约 167 次成功对象上传/秒；下载 1GiB 至少需要平均约 17MiB/s，上传带宽则取决于解压后总大小。实际是否达到 60 秒必须用目标机器、真实 ZIP 和 S3 测量，模拟服务测试不能代替实际吞吐验证。

支持 Store、Deflate 和 ZIP64；不支持加密、符号链接、特殊文件、不安全路径或重复目标文件。源 S3 必须支持 Range，并提供强 ETag 或版本号以固定源对象；读取失败最多尝试 3 次。源与目标共用 endpoint、凭据和 region，可位于不同桶。目的地址始终作为前缀，省略末尾 `/` 时自动补齐。

默认先检查目标前缀为空，并使用条件写入防止覆盖；`--force` 允许覆盖，但始终禁止覆盖源 ZIP。每个对象提交前校验解压大小与 CRC。失败或 Ctrl+C 时取消工作并中止未完成的 multipart 上传；清理失败会一并报告。已成功提交的文件会保留，整个解压操作不提供跨对象事务回滚。

## 查看 S3 目录树

```bash
s3tree s3://my-bucket/
s3flow tree -p production s3://my-bucket/logs/
s3tree -s s3://my-bucket/logs/
```

`s3tree` 和 `s3flow s3tree` 与 `s3flow tree` 等效。可指定整个桶或目录前缀，末尾的 `/` 可省略。命令只调用分页的 `ListObjectsV2`，需要目标桶的 `s3:ListBucket` 权限。输出按名称排序，目录以 `/` 标记，末尾统计目录和对象数。加 `-s` 或 `--size` 会在对象名称后显示 `B`、`KiB`、`MiB` 等单位的大小，数据来自同一份对象列表。

## 统计 S3 容量

```bash
s3flow du s3://my-bucket/logs/         # 按一级子前缀汇总并按容量降序排列
s3du -p production s3://my-bucket --top 10
s3du -sb s3://my-bucket/logs/          # 只看对象总数和精确字节数
```

`s3du`、`s3flow du` 和 `s3flow s3du` 等效。桶名或目录前缀末尾的 `/` 可以省略。表格依次显示大小、对象数和 S3 路径，列之间用制表符分隔。直属对象合并到 `(direct objects)` 行，末尾的 `(total)` 统计整个所选范围。`--top N` 只限制明细行数，`-s/--summarize` 只显示合计，`-b/--bytes` 以整数显示字节数。

统计使用分页的 `ListObjectsV2`，需要 `s3:ListBucket` 权限。大小来自当前可见对象的内容长度，排除历史版本、未完成的分片上传和以 `/` 结尾的零字节目录标记。普通零字节文件计为一个对象。

## 计算文件和 S3 对象的 MD5

```bash
# 单个对象，或混合指定多个本地文件和 S3 对象
s3flow md5sum s3://my-bucket/reports/data.bin
s3md5sum -p production "./月度 报表.csv" s3://my-bucket/reports/data.bin ./data.bin

# 在项目根目录直接试用，重复路径会产生独立的结果
s3flow md5sum README.md LICENSE README.md
s3md5sum --plain README.md LICENSE
s3flow md5sum README.md LICENSE > checksums.md5
s3md5sum --table README.md LICENSE > results.txt
```

`s3flow md5sum`、`s3md5sum` 和 `s3flow s3md5sum` 等效。每次至少指定一个普通文件或完整的 `s3://bucket/key`，按输入顺序逐个处理。目录、桶根、以 `/` 结尾的前缀和标准输入 `-` 不受支持，不进行递归。文件名以连字符开头时可写成 `s3md5sum -- -report.csv`。

- **终端表格**按行显示路径、完整的 MD5 和状态。长路径自动折行，窄屏时摘要另起一行。读取耗时较长时会动态显示当前序号和已读字节数。命令结束后表格留在终端，便于查看和复制。按 Ctrl+C 可取消，已完成的结果会保留。
- **重定向和管道**默认只输出成功项，每行是 32 位小写十六进制 MD5、两个空格和输入路径。错误写到标准错误流。反斜杠、换行、回车按 GNU `md5sum` 的规则转义。为防止控制终端，ESC 等特殊字符使用可见转义，这类路径不能直接用 `md5sum -c` 还原。
- **切换显示**可用 `--plain` 强制纯文本，或用 `--table` 在重定向时保留静态表格。两者互斥。重定向时均无颜色和进度动画。
- **失败处理**会显示原因并继续处理后续路径。失败或中断的文件没有校验值。全部成功返回 0，读取失败返回 1，参数或配置有误返回 2，取消返回 130。

本地文件无需 AWS 配置。S3 沿用 `-p/--profile`、`--aws`、`--endpoint` 等选项，读取对象需要 `s3:GetObject` 权限。命令流式读取全部原始字节，不解压、不落盘。分片上传等情况下 ETag 可能与内容 MD5 不同，因此始终按实际内容计算。

## 增量同步、复制、移动和临时下载链接

```bash
# 预览本地到 S3 的增量同步，去掉 --dryrun 后执行
s3sync ./data/ s3://my-bucket/data/ --dryrun
s3flow sync s3://my-bucket/data/ ./mirror/

# 同一 S3 服务内跨桶复制，或移动单个对象
s3cp -r s3://my-bucket/reports/ s3://backup-bucket/reports/
s3mv s3://my-bucket/draft.csv s3://my-bucket/final.csv

# 将对象直接写到标准输出或从标准输入上传
s3cp s3://my-bucket/config.json - | jq .
printf 'hello' | s3cp - s3://my-bucket/hello.txt

# 生成有效期为 15 分钟的 GET 链接
s3presign -p production s3://my-bucket/report.csv --expires-in 900
```

- **同步**。支持本地目录到 S3、S3 到本地目录，以及同一 endpoint 的两个 S3 前缀。按相对路径比较文件，在目标缺失、大小不同或源的修改时间较新时复制。时间按秒比较，同大小且同一秒内的内容变更可能跳过。下载会保留对象的修改时间。默认保留目标独有的文件，显式传入 `--delete` 后，只在所有复制成功后才清理这些文件。可用 `--delete --dryrun` 预览完整计划。
- **复制和移动**。默认处理单个文件，目录或前缀使用 `-r`。单文件的目标是已有本地目录、桶根或以 `/` 结尾的前缀时沿用源文件名。覆盖同名目标需加 `--force`。`mv` 在目标提交成功后才删除对应源文件。S3 源使用 ETag 条件删除，若删除失败，命令会报告已保存的目标地址。批量操作逐个文件生效，空目录和零字节目录标记会跳过。
- **大对象和管道**。S3 到 S3 使用服务端复制，超过 5 GiB 时自动分片复制。分片复制会读取源对象的元数据和标签，带标签的对象需要相应的标签读写权限。默认分片 128 MiB、并发 16，可用 `--part-size` 和 `-j/--concurrency` 调整。以 `-` 为目标时，标准输出只有对象内容。以 `-` 为源时，输入会暂存到本地临时文件，供分片读取和重试。
- **临时下载链接**。`presign` 的标准输出只有签名 URL，默认 3600 秒，`--expires-in` 接受 1 至 604800 秒。使用临时凭据时，链接最迟随凭据到期。源对象使用普通 S3 URI，区域、endpoint 和凭据沿用所选 AWS 配置。

## 代码结构

- `cmd/s3flow/`：Cobra 根命令、子命令装配、自更新入口与退出码。
- `cmd/s3get/`、`cmd/s3push/`、`cmd/s3unzip/`、`cmd/s3rg/`、`cmd/s3tree/`、`cmd/s3du/`、`cmd/s3md5sum/`、`cmd/s3sync/`、`cmd/s3cp/`、`cmd/s3mv/` 和 `cmd/s3presign/`：独立入口。
- `internal/get/`、`internal/push/`：可复用的下载、上传实现，以及各自的参数、界面和测试。
- `internal/unzip/`：ZIP 索引读取、分片下载、流式解压、并行上传及校验清理。
- `internal/objectcmd/`：容量统计、多文件 MD5 校验、增量同步、复制、移动和 GET URL 签名。
- `internal/tree/`：分页列举 S3 对象和输出目录树。
- `internal/pkg/`：共用的 AWS 配置、连接参数、S3 客户端、URI 解析、参数分区、字节大小和分片规划。
- `internal/update/`：原生更新检测、下载进度、重试、校验和可执行文件替换。

`command.go` 将 Cobra 子命令绑定到共享实现；`run.go` 负责传输执行流程，`cli.go` 负责参数定义和配置解析，`logic.go` 负责传输逻辑，`ui.go` 展示动态进度。统一入口在同一进程中执行 get/push/unzip，不启动其他命令进程。

## 搜索 S3 对象内容

```bash
s3flow rg -n 'ERROR|WARN' s3://my-bucket/logs/
s3rg -Fic -g '*.log.gz' 'connection refused' s3://my-bucket/logs/
s3rg -q -e 'trace-123' -e 'trace-456' s3://my-bucket/logs/app.log
```

`s3rg` 和 `s3flow s3rg` 与 `s3flow rg` 等效。接受多个 S3 URI，支持单对象、前缀和整桶搜索。以 `/` 结尾的 URI 直接作为前缀，其余路径优先查找同名对象。使用 Go 正则表达式，`-e` 可重复指定模式，`-F` 按字面量匹配，`-i` 忽略大小写，`-v` 选择未匹配的行。可使用现有的 `-p/--profile`、`--Endpoint` 等连接参数。

`-n` 显示行号，`-c` 按对象统计匹配行数，`-l` 列出匹配对象，`-q` 命中后立即结束搜索且省略结果输出。退出码 `0` 表示有匹配，`1` 表示无匹配，`2` 表示参数错误或搜索失败。搜索结果写入 stdout，错误写入 stderr。

用 `-j` 设置并发对象数。`-g` 可重复指定，含 `/` 的模式匹配前缀下的相对路径，其余匹配文件名。`*` 匹配一层路径段，`**/` 可跨零层或多层目录，`!` 开头的排除模式优先。直接指定的对象不受 `-g` 过滤。搜索流式处理普通文本及 `.gz`、`.gzip` 对象，单行上限为 16 MiB，并发结果按处理进度输出。

### 内容索引

```bash
s3flow rg --index-build s3://my-bucket/logs/
s3flow rg --index-stats -i 'timed out' s3://my-bucket/logs/
s3flow rg --no-index -i 'timed out' s3://my-bucket/logs/
```

`--index-build` 为普通文本和 gzip 对象构建内容索引，将索引写入前缀下的 `.s3rg/`。重复执行时只读取新增、变化或上次未能读取的对象。`--index-rebuild` 重新读取整个前缀。构建需要索引位置的写权限和 S3 条件写入支持。可用 `--index s3://my-indexes/logs/` 把索引放到另一个前缀或桶中，搜索时指定同一个位置。用 `--no-decompress` 按存储字节构建及搜索。

搜索会查找适用的索引，只在对象大小、ETag、解压方式一致且索引能证明对象里没有匹配时跳过下载。未覆盖或更新后的对象仍会被搜索。`--index-stats` 在 stderr 报告跳过的对象数和索引读取量。

### s3rg 扫描基准

在 Linux amd64、Intel Core i5-1345U、Go 1.25.0 上，使用 Go 标准库正则路径作为基线，以 `^ERROR` 统计单个对象的匹配行。每次扫描 8.5 MiB 日志，表中为三轮中位数。

| 输入 | 每次耗时 | 扫描吞吐 |
| --- | ---: | ---: |
| 纯文本 | 11.14 ms | 800 MB/s |
| gzip | 12.34 ms | 722 MB/s |

数据从内存读取，gzip 吞吐按解压后的字节数计算。该基准只测单对象扫描与解压，未计入 S3 请求、网络传输或多对象并行的影响。

```bash
go test ./internal/rg -run '^$' -bench '^BenchmarkScanObject$' -benchtime=500ms -count=3
```

对同一份内存日志统计匹配行，纯字面量和行首锚定字面量可自动使用字节匹配快路径，无需指定 `-F`。下表为三轮吞吐中位数。

| 模式 | Go 正则基线 | 字节匹配快路径 |
| --- | ---: | ---: |
| `timed out` | 528 MB/s | 1,711 MB/s |
| `^ERROR` | 742 MB/s | 1,757 MB/s |

并发前缀基准使用本地模拟 S3 HTTP 服务，返回两页对象列表，每次对象 GET 加入 1 ms 固定延迟。小对象组的第二页额外延迟 20 ms，模拟两批 GET 之间的空档。下表为五轮总耗时中位数，使用 `-Fc` 输出每个对象的匹配行数。

| 前缀内容 | 对象 GET 次数 | 对象响应体总字节数 | `-j 1` | `-j 4` | `-j 16` |
| --- | ---: | ---: | ---: | ---: | ---: |
| 256 个小对象 | 256 | 2,228,224 | 506 ms | 172 ms | 90 ms |
| 8 个大对象 | 8 | 71,303,168 | 107 ms | 39 ms | 24 ms |
| 32 个 gzip 对象 | 32 | 245,152 | 187 ms | 46 ms | 21 ms |

该基准经过真实的 AWS SDK 客户端、本地 HTTP 连接和搜索 worker，模拟响应存放在内存中。结果用于比较并发档位，实际 S3 耗时取决于网络、存储和日志内容。基准还输出 `first-ns/op`（到首次输出计数的平均耗时）和 `connections/op`（每次搜索新建的 TCP 连接数）。在小对象组使用 `-j 32` 时，按并发保留空闲连接使每次搜索新建的 TCP 连接从约 66 条降到 32 条，总耗时中位数从 84 ms 降到 81 ms。

高命中率输出基准以内存对象作为输入，用 8 个 worker 扫描并格式化 131,072 条带 URI 和行号的结果。将完整记录按最多 32 KiB 分批写出后，输出写入次数从 131,072 次降到 304 次，耗时中位数从 103.5 ms 降到 3.0 ms。该测试使用内存计数器接收结果，实际终端或管道的吞吐取决于接收方速度。

```bash
go test ./internal/rg -run '^$' -bench 'Benchmark(LiteralMatch|SearchPrefix|SearchOutput)$' -benchtime=300ms -count=5
```
