import { render, screen } from '@testing-library/react-native';

import { NetworkBadge } from '@/components/network-badge';

test('says devnet is a test network and that nothing is traded', async () => {
  await render(<NetworkBadge network="devnet" />);

  expect(screen.getByText('Solana devnet')).toBeOnTheScreen();
  expect(screen.getByText(/test network/i)).toBeOnTheScreen();
  expect(screen.getByText(/mainnet prices/i)).toBeOnTheScreen();
});

test('names mainnet plainly, with no test-network text', async () => {
  await render(<NetworkBadge network="mainnet-beta" />);

  expect(screen.getByText('Solana mainnet')).toBeOnTheScreen();
  expect(screen.queryByText(/test network/i)).toBeNull();
});
