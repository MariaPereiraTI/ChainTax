import { fireEvent, render, screen } from '@testing-library/react-native';

import { sampleWalletEvents } from '@/api/sample-data';
import { PriceProofSheet } from '@/components/price-proof-sheet';

const [swap, receipt] = sampleWalletEvents('EPjFWdd5AufqSSqeM2qN1xzybapC8G4wEGGkZwyTDt1v').transactions;

test('stays closed when nothing was tapped', async () => {
  await render(<PriceProofSheet subject={null} onClose={jest.fn()} />);

  expect(screen.queryByText('Why this number?')).toBeNull();
});

test('explains a reference value with the evidence from the claim', async () => {
  await render(<PriceProofSheet subject={{ title: '−1.5 SOL', claim: swap.events[0].price }} onClose={jest.fn()} />);

  expect(screen.getByText('Why this number?')).toBeOnTheScreen();
  expect(screen.getByText('−1.5 SOL')).toBeOnTheScreen();
  expect(screen.getByText(/≈ \$213\.15/)).toBeOnTheScreen();
  expect(screen.getByText('Reference')).toBeOnTheScreen();
  expect(screen.getByText('Range $212.70 to $214.35')).toBeOnTheScreen();
  expect(screen.getByText(/CoinGecko candle, 22 min 5 s from the transaction/)).toBeOnTheScreen();
  expect(screen.getByText('Price per unit')).toBeOnTheScreen();
  expect(screen.getByText('Candle')).toBeOnTheScreen();
});

test('keeps the request and the hash folded until asked for', async () => {
  await render(<PriceProofSheet subject={{ title: '−1.5 SOL', claim: swap.events[0].price }} onClose={jest.fn()} />);
  expect(screen.queryByText(/GET \/coins/)).toBeNull();
  expect(screen.queryByText('0'.repeat(64))).toBeNull();
  expect(screen.queryByText('CoinGecko, hourly candle')).toBeNull();

  await fireEvent.press(screen.getByText('Show technical details'));

  expect(screen.getByText('CoinGecko, hourly candle')).toBeOnTheScreen();
  expect(screen.getByText('22 min 5 s')).toBeOnTheScreen();
  expect(screen.getByText(/GET \/coins\/solana\/ohlc\/range\?/)).toBeOnTheScreen();
  expect(screen.getByText('0'.repeat(64))).toBeOnTheScreen();
  expect(screen.getByText('Hide technical details')).toBeOnTheScreen();
});

test('leaves the range out when both ends show the same amount', async () => {
  await render(<PriceProofSheet subject={{ title: 'Network fee', claim: swap.fee!.price }} onClose={jest.fn()} />);

  expect(screen.getByText(/≈ \$0\.00/)).toBeOnTheScreen();
  expect(screen.queryByText(/Range/)).toBeNull();
});

test('explains that a missing price is not guessed and not counted', async () => {
  await render(<PriceProofSheet subject={{ title: '+9,000,000 DezX…B263', claim: receipt.events[0].price }} onClose={jest.fn()} />);

  expect(screen.getAllByText('No price').length).toBeGreaterThan(0);
  expect(screen.getByText('Asset not supported yet')).toBeOnTheScreen();
  expect(screen.getByText(/not counted in any USD total/)).toBeOnTheScreen();
  expect(screen.queryByText(/Response hash/)).toBeNull();
});

test('closes from the button', async () => {
  const onClose = jest.fn();
  await render(<PriceProofSheet subject={{ title: '−1.5 SOL', claim: swap.events[0].price }} onClose={onClose} />);

  await fireEvent.press(screen.getByRole('button', { name: 'Close' }));

  expect(onClose).toHaveBeenCalled();
});

test('tells the user a price from liquidity pools is weaker evidence', async () => {
  const claim = {
    ...swap.events[0].price,
    basis: 'pools',
    pools: [
      { address: 'A'.repeat(44), reserve_usd: '9000', volume_usd: '500', point_usd: '0.5', lo_usd: '0.4', hi_usd: '0.6', used: true, dropped: null, source: null, queried_at: null, raw_hash: null },
      { address: 'B'.repeat(44), reserve_usd: '8000', volume_usd: '400', point_usd: '0.51', lo_usd: '0.4', hi_usd: '0.6', used: true, dropped: null, source: null, queried_at: null, raw_hash: null },
    ],
  } as unknown as typeof swap.events[0]['price'];
  await render(<PriceProofSheet subject={{ title: '+100 TOKEN', claim }} onClose={jest.fn()} />);

  expect(screen.getByText(/2 of 2 liquidity pools/)).toBeOnTheScreen();
  expect(screen.getByText('Pools counted')).toBeOnTheScreen();
  expect(screen.queryByText(/CoinGecko candle/)).toBeNull();
});
