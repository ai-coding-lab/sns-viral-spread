# sns-viral-spread

## 概要

SNS上での情報拡散（バイラルスプレッド）をシミュレーションし、特にフェイクニュースと訂正情報の競合を可視化するWebアプリ。
数百万〜数千万のユーザーエージェントによる大規模シミュレーションで、情報が広がる様子をリアルタイムに描画する。

## 要件

### 機能要件

#### Phase 1: コア機能（必須）

- **大規模SNSネットワーク**
    - 目標ユーザー数: 100万〜1000万人
    - スケールフリーネットワーク（インフルエンサー構造）
    - フォロー関係に基づく情報伝播

- **情報拡散モデル**
    - SIRモデルベース（感染症モデルを応用）
        - S (Susceptible): 未接触
        - I (Infected): 情報を持ち拡散中
        - R (Recovered): 興味を失った/拡散停止
    - 2種類の情報が競合:
        - **赤: フェイクニュース**（センセーショナル、拡散しやすい）
        - **青: 訂正情報/ファクトチェック**（拡散しにくいが効果あり）

- **拡散パラメータ**
    - フェイクニュース拡散率: 高（センセーショナル）
    - 訂正情報拡散率: 低〜中
    - 訂正情報による「免疫」効果
    - インフルエンサーの影響力

- **サーバーサイドレンダリング**
    - ネットワークを空間に配置
    - 各ユーザーを点で描画
    - 情報状態で色分け
    - 拡散の波が広がる様子をアニメーション
    - HLSストリーミング配信

#### Phase 2: シナリオ機能

- **初期条件設定**
    - フェイクニュース発信源（どのノードから始まるか）
    - 訂正情報発信タイミング（遅延時間）
    - 発信源の影響力（一般ユーザー or インフルエンサー）

- **プリセットシナリオ**
    - 「インフルエンサーがフェイク拡散」
    - 「一般ユーザー発 → バイラル化」
    - 「即座にファクトチェック」
    - 「遅延ファクトチェック（手遅れパターン）」

#### Phase 3: インタラクティブ機能

- **介入操作**
    - 任意のタイミングで訂正情報を投入
    - 特定ユーザー（インフルエンサー）による訂正
    - プラットフォーム介入（拡散速度制限）

- **パラメータ調整**
    - 拡散率
    - 忘却率
    - 訂正情報の効果

- **分析表示**
    - 感染者数の時系列グラフ
    - 最終的な到達率
    - 訂正情報の効果測定

### 非機能要件

- **パフォーマンス**
    - 目標FPS: 30fps
    - 効率的なネットワークトラバーサル

- **画面サイズ**
    - 9:16縦長

## 技術スタック

### バックエンド

| コンポーネント | 技術 | 理由 |
|---------------|------|------|
| 計算エンジン | Go | 並列処理 |
| ネットワーク | 隣接リスト (CSR) | メモリ効率 |
| 拡散モデル | SIR + 競合 | 情報拡散の標準モデル |
| レイアウト | 力学モデル (事前計算) | ネットワーク可視化 |
| レンダリング | Go + image | 高速描画 |
| エンコード | FFmpeg | HLS生成 |

### 拡散モデル

```
各ユーザーの状態:
  - S: 未接触（灰色）
  - I_fake: フェイクニュース拡散中（赤）
  - I_fact: 訂正情報拡散中（青）
  - R_fake: フェイクを信じたまま（暗い赤）
  - R_fact: 訂正を受け入れた（暗い青）
  - R_immune: 訂正で免疫獲得（緑）

状態遷移:
  S → I_fake:  フェイクに接触して信じる (rate: β_fake)
  S → I_fact:  訂正に接触して信じる (rate: β_fact)
  I_fake → R_fake:  拡散をやめる (rate: γ)
  I_fake → I_fact:  訂正を受けて転向 (rate: δ)
  I_fact → R_fact:  拡散をやめる (rate: γ)
  S + 訂正接触 → R_immune:  免疫獲得
```

## アーキテクチャ

```mermaid
flowchart TB
    subgraph Backend["Backend Container"]
        Network[SNSネットワーク生成<br>スケールフリー]
        Layout[レイアウト計算<br>力学モデル]
        Spread[拡散シミュレーション<br>SIRモデル]
        Stats[統計計算]
        Render[レンダリング]
        Encoder[FFmpeg]
    end

    Network --> Layout
    Network --> Spread
    Spread --> Stats
    Spread --> Render --> Encoder

    subgraph Client["Browser"]
        Video[HLS Player]
        UI[Scenario Controls]
        Graph[Time Series Graph]
    end

    Encoder -->|HLS| Video
    UI -->|WebSocket| Backend
    Stats -->|WebSocket| Graph
```

## 視覚仕様

### カラーマッピング

```
ユーザー状態 → 色:
  S (未接触):           灰色 (#888)
  I_fake (フェイク拡散): 明るい赤 (#FF4444)
  I_fact (訂正拡散):     明るい青 (#4444FF)
  R_fake (フェイク信者): 暗い赤 (#882222)
  R_fact (訂正受容):     暗い青 (#222288)
  R_immune (免疫):       緑 (#44AA44)
```

### ネットワークレイアウト

```
┌─────────────┐
│     ★       │  ← インフルエンサー（大きな点）
│   · · · ·   │
│  ·  ·★· ·   │
│ ·  ·  ·  ·  │  ← 一般ユーザー（小さな点）
│  · · · ·    │
│   ·   ★ ·   │
│  ·  · · ·   │
├─────────────┤
│ [グラフ]    │  ← 時系列統計
└─────────────┘
```

### 拡散波の可視化

```
時間経過:
t=0:   ★赤 (フェイク発信)
t=10:  赤が周囲に広がる波
t=30:  ★青 (訂正情報発信)
t=50:  赤と青の波が衝突
t=100: 最終状態（赤青混在 or どちらかが優勢）
```

### 統計グラフ（画面下部）

```
    │
感染│   ╱╲  ← フェイク（赤）
者数│  ╱  ╲___
    │ ╱     ╱╲  ← 訂正（青）
    │╱     ╱  ╲__
    └──────────────→ 時間
```

## API仕様

### WebSocket メッセージ

```json
// シナリオ選択
{
  "type": "scenario",
  "name": "influencer_fake",
  "networkSize": 1000000,
  "fakeSource": "influencer",
  "factDelay": 100
}

// 介入操作
{
  "type": "intervention",
  "action": "inject_fact",
  "sourceNode": "random_influencer",
  "time": "now"
}

// パラメータ変更
{
  "type": "params",
  "fakeSpreadRate": 0.3,
  "factSpreadRate": 0.15,
  "correctionEffect": 0.5
}
```

### 統計通知

```json
{
  "type": "stats",
  "time": 150,
  "susceptible": 523000,
  "infectedFake": 234000,
  "infectedFact": 89000,
  "recoveredFake": 112000,
  "recoveredFact": 42000,
  "immune": 0
}
```

## 成功基準

- [ ] 100万ユーザー以上のネットワークでシミュレーション動作
- [ ] フェイクニュースの急速な拡散が視覚化される
- [ ] 訂正情報の投入タイミングによる効果の違いが明確
- [ ] 「手遅れ」パターンと「間に合う」パターンの差が体感できる
- [ ] 時系列グラフで拡散状況が把握できる

## 配信方式

### オフラインレンダリング方式

リアルタイムHLSストリーミングではなく、**オフラインレンダリング方式**を採用する。

**アプローチ**:

- サーバー上でフレームを連番画像として生成
- FFmpegで動画ファイル（MP4/WebM）にエンコード
- 完成した動画をHTTP配信
- 待機画面＋プログレス表示でユーザーに進捗を通知

**UX**:

- ブラウザでシナリオ選択 → 「生成開始」ボタン
- 進捗バー表示（推定残り時間付き）
- 完了後、動画プレイヤーで再生

## 参考

- [SIR Model](https://en.wikipedia.org/wiki/Compartmental_models_in_epidemiology)
- [Information Cascades](https://en.wikipedia.org/wiki/Information_cascade)
- [Misinformation Spread Research](https://science.sciencemag.org/content/359/6380/1146)
- [Twitter/X Birdwatch (Community Notes)](https://twitter.github.io/communitynotes/)
