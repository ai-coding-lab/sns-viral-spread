# SNS Viral Spread Simulator

SNS上での情報拡散（バイラルスプレッド）をシミュレーションし、フェイクニュースと訂正情報の競合を可視化するWebアプリケーション。

## Features

- Scale-free network generation using Barabási-Albert model
- SIR-based information spread simulation
- Competition between fake news and fact-check information
- Server-side rendering with video output
- Real-time progress tracking via WebSocket

## Quick Start

```bash
docker compose up --build
```

Access at http://localhost:8888

## Architecture

- **Backend**: Go (network generation, simulation, rendering)
- **Frontend**: HTML/CSS/JavaScript
- **Video Encoding**: FFmpeg

---

# SNS バイラルスプレッド シミュレーター

SNS上でのフェイクニュースと訂正情報の拡散競合を可視化するシミュレーションアプリ。

## 機能

- Barabási-Albertモデルによるスケールフリーネットワーク生成
- SIRモデルベースの情報拡散シミュレーション
- フェイクニュース vs 訂正情報の競合可視化
- サーバーサイドレンダリング + 動画出力
- WebSocketによるリアルタイム進捗表示

## クイックスタート

```bash
docker compose up --build
```

http://localhost:8888 でアクセス
