import type { MetadataRoute } from "next";

export default function manifest(): MetadataRoute.Manifest {
  return {
    name: "Aurelia — 個人智慧資產管理系統",
    short_name: "Aurelia",
    description: "高隱私、高自動化、結合 Gemini BYOK AI 助理的個人全資產與旅遊分帳管理平台",
    start_url: "/",
    display: "standalone",
    background_color: "#0b0f17",
    theme_color: "#0b0f17",
    orientation: "portrait-primary",
    icons: [
      {
        src: "/icon.svg",
        sizes: "any",
        type: "image/svg+xml",
        purpose: "any",
      },
      {
        src: "/icon.svg",
        sizes: "any",
        type: "image/svg+xml",
        purpose: "maskable",
      },
    ],
    shortcuts: [
      {
        name: "快速記帳",
        short_name: "記帳",
        description: "立即開啟快速記帳或拍收據入帳",
        url: "/expenses?quickAdd=1",
      },
      {
        name: "旅遊分帳",
        short_name: "旅遊",
        description: "管理旅遊共同花費與貪婪結算",
        url: "/trips",
      },
      {
        name: "年度財務回顧",
        short_name: "年報",
        description: "檢視年度總收支、儲蓄率與投資股息",
        url: "/reports/annual",
      },
    ],
  };
}
