import Document, { Html, Head, Main, NextScript } from 'next/document'

export default class MyDocument extends Document {
  render(): JSX.Element {
    return (
      <Html lang={this.props.__NEXT_DATA__.locale ?? 'ru'}>
        <Head>
          <link rel="icon" href="/eco-icon.svg" type="image/svg+xml" />
          <link rel="manifest" href="/site.webmanifest" />
          <meta name="theme-color" content="#70E852" />
        </Head>
        <body>
          <Main />
          <NextScript />
        </body>
      </Html>
    )
  }
}
