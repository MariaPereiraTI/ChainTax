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
  expect(screen.getByText('CoinGecko, hourly candle')).toBeOnTheScreen();
  expect(screen.getByText('22 min 5 s')).toBeOnTheScreen();
  expect(screen.getByText(/GET \/coins\/solana\/ohlc\/range\?/)).toBeOnTheScreen();
  expect(screen.getByText('0'.repeat(64))).toBeOnTheScreen();
});

test('explains that a missing price is not guessed and not counted', async () => {
  await render(<PriceProofSheet subject={{ title: '+9,000,000 DezX…B263', claim: receipt.events[0].price }} onClose={jest.fn()} />);

  expect(screen.getByText('No price')).toBeOnTheScreen();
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
