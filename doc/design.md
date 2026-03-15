# SNS Viral Spread - 設計ドキュメント

## ディレクトリ構成

```
sns-viral-spread/
├── PROMPT.md                 # 要件定義
├── README.md                 # プロジェクト説明
├── CONVERSATION.md           # 設計判断ログ
├── docker-compose.yml        # Docker構成
├── Dockerfile.backend        # バックエンドビルド
├── Dockerfile.frontend       # フロントエンドビルド
├── nginx.conf                # Nginx設定
├── .gitignore
├── doc/
│   └── design.md             # 本ドキュメント
└── src/
    ├── backend/
    │   ├── main.go           # エントリーポイント
    │   ├── go.mod
    │   ├── go.sum
    │   ├── network/
    │   │   ├── graph.go      # CSRグラフ構造
    │   │   └── barabasi.go   # スケールフリー生成
    │   ├── layout/
    │   │   └── force.go      # レイアウト計算
    │   ├── spread/
    │   │   └── sir.go        # SIR拡散モデル
    │   ├── render/
    │   │   └── frame.go      # フレームレンダリング
    │   ├── video/
    │   │   └── ffmpeg.go     # 動画エンコード
    │   └── api/
    │       └── handler.go    # HTTP/WebSocket API
    ├── index.html             # メインUI
    ├── summary.html           # サマリーページ
    └── narration-script.json  # ナレーション台本
```

## 使用ライブラリ

| ライブラリ | バージョン | 用途 |
|-----------|----------|------|
| gorilla/websocket | 1.5.1 | WebSocket通信 |
| Go標準 image/png | - | フレーム画像生成 |
| FFmpeg | Alpine版 | 動画エンコード |

## コンテナレベルのデータフロー

```mermaid
flowchart LR
    subgraph Docker["Docker Compose"]
        subgraph Backend["backend:8080"]
            API[API Server]
            Sim[Simulation Engine]
            Render[Renderer]
            FFmpeg[FFmpeg Encoder]
        end

        subgraph Frontend["frontend:80"]
            Nginx[Nginx]
            Static[Static Files]
        end

        Volume[(video-output)]
    end

    Browser[Browser :8888]

    Browser -->|HTTP/WS| Nginx
    Nginx -->|/api, /ws| API
    Nginx -->|/| Static
    Nginx -->|/videos| Volume

    API --> Sim
    Sim --> Render
    Render --> FFmpeg
    FFmpeg --> Volume
```

## モジュールレベルのデータフロー

```mermaid
flowchart TB
    subgraph api["api/handler.go"]
        Handler[HTTP Handler]
        WS[WebSocket Handler]
    end

    subgraph network["network/"]
        Barabasi[barabasi.go]
        Graph[graph.go]
    end

    subgraph layout["layout/"]
        Force[force.go]
    end

    subgraph spread["spread/"]
        SIR[sir.go]
    end

    subgraph render["render/"]
        Frame[frame.go]
    end

    subgraph video["video/"]
        Encoder[ffmpeg.go]
    end

    Handler --> Barabasi
    Barabasi --> Graph
    Graph --> Force
    Graph --> SIR
    Force --> Frame
    SIR --> Frame
    Frame --> Encoder
    SIR -->|stats| WS
```

## SIR拡散モデル状態遷移図

```mermaid
stateDiagram-v2
    [*] --> S: Initial

    S --> I_fake: Exposed to fake (β_fake)
    S --> I_fact: Exposed to fact (β_fact)
    S --> R_immune: Fact exposure + immunity

    I_fake --> R_fake: Recovery (γ)
    I_fake --> I_fact: Conversion (δ)

    I_fact --> R_fact: Recovery (γ)

    R_fake --> [*]
    R_fact --> [*]
    R_immune --> [*]
```

## 状態と色のマッピング

| 状態 | 説明 | 色 |
|------|------|-----|
| S (Susceptible) | 未接触 | #888888 (灰) |
| I_fake | フェイク拡散中 | #FF4444 (明赤) |
| I_fact | 訂正拡散中 | #4488FF (明青) |
| R_fake | フェイク信者（停止） | #882222 (暗赤) |
| R_fact | 訂正受容（停止） | #224488 (暗青) |
| R_immune | 免疫獲得 | #44AA44 (緑) |

## API仕様

### POST /api/simulate

シミュレーション開始

**Request:**
```json
{
  "networkSize": 100000,
  "fakeSource": "influencer",
  "factDelay": 50,
  "factSource": "influencer",
  "betaFake": 0.15,
  "betaFact": 0.08,
  "duration": 300,
  "fps": 30
}
```

**Response:**
```json
{
  "jobId": "sim_1234567890"
}
```

### GET /api/status/{jobId}

ジョブ状態取得

**Response:**
```json
{
  "id": "sim_1234567890",
  "status": "running",
  "progress": 0.45,
  "currentStep": 135,
  "totalSteps": 300,
  "stats": {
    "Time": 135,
    "Susceptible": 52000,
    "InfectedFake": 23000,
    "InfectedFact": 8000,
    "RecoveredFake": 11000,
    "RecoveredFact": 4000,
    "Immune": 2000
  }
}
```

### WebSocket /ws

リアルタイム進捗更新

**Subscribe:**
```json
{
  "type": "subscribe",
  "jobId": "sim_1234567890"
}
```

**Updates:**
同じ形式でジョブ状態が100msごとに送信される
